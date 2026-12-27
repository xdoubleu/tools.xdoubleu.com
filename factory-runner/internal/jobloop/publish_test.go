package jobloop_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

// fakeGitHub opens "pull requests" in memory.
type fakeGitHub struct {
	mu     sync.Mutex
	opened []jobloop.PullRequest
	tokens []string
	url    string
	err    error
	// failFirst makes the first calls fail with err, then succeed.
	failFirst int
	// statuses answer PullRequestStatus in turn, the last one repeating; none
	// means the pull request is merged at once.
	statuses []jobloop.PullStatus
	reads    int
	// head fills in the HeadSHA of a status that has none; onRead runs on each read.
	head       func() string
	onRead     func()
	statusErrs int
	// commitStatuses records SetCommitStatus; statusPostErr fails it.
	commitStatuses []jobloop.CommitStatus
	statusPostErr  error
	// merged answers MergedPullRequest, failing with mergedErr.
	merged    string
	mergedErr error
}

func (f *fakeGitHub) MergedPullRequest(
	context.Context, string, jobloop.BranchRef,
) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.merged, f.mergedErr
}

func (f *fakeGitHub) PullRequestStatus(
	context.Context, string, jobloop.PullRef,
) (jobloop.PullStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	if f.onRead != nil {
		f.onRead()
	}
	if f.statusErrs > 0 {
		f.statusErrs--
		return jobloop.PullStatus{}, errors.New("status 502")
	}
	if len(f.statuses) == 0 {
		return jobloop.PullStatus{
			State: jobloop.PullMerged, HeadSHA: "", CI: "", Failed: nil, Conflict: false,
			NoChecks: false,
		}, nil
	}
	st := f.statuses[0]
	if len(f.statuses) > 1 {
		f.statuses = f.statuses[1:]
	}
	if st.HeadSHA == "" && f.head != nil {
		st.HeadSHA = f.head()
	}
	return st, nil
}

func (f *fakeGitHub) SetCommitStatus(
	_ context.Context, _ string, s jobloop.CommitStatus,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commitStatuses = append(f.commitStatuses, s)
	return f.statusPostErr
}

func (f *fakeGitHub) OpenPullRequest(
	_ context.Context, token string, pr jobloop.PullRequest,
) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, pr)
	f.tokens = append(f.tokens, token)
	if f.failFirst > 0 && len(f.opened) > f.failFirst {
		return f.url, nil
	}
	return f.url, f.err
}

const pushToken = "ghs_pushtoken_123456"

// publishing is a job env whose runner pushes to its local bare remote and opens
// pull requests on a fake GitHub; the push's argv and environment are recorded.
type publishing struct {
	*jobEnv
	gh   *fakeGitHub
	logs *bytes.Buffer
	mu   sync.Mutex
	args [][]string
	envs [][]string
}

func newPublishing(
	t *testing.T,
	sandbox func(context.Context, jobloop.SandboxSpec) (int, error),
) *publishing {
	t.Helper()
	env := newEnv(t, sandbox, newJob())
	p := &publishing{
		jobEnv: env, logs: &bytes.Buffer{}, mu: sync.Mutex{}, args: nil, envs: nil,
		gh: &fakeGitHub{
			mu: sync.Mutex{}, opened: nil, tokens: nil, err: nil, failFirst: 0,
			statuses: nil, reads: 0, head: nil, onRead: nil, statusErrs: 0,
			commitStatuses: nil, statusPostErr: nil, merged: "", mergedErr: nil,
			url: "https://github.com/xdoubleu/tools.xdoubleu.com/pull/7",
		},
	}
	env.api.pushToken = pushToken
	env.runner.GitHub = p.gh
	env.runner.ServerURL = "https://tools.example.com/"
	env.runner.PublishRetry = time.Millisecond
	env.runner.Log = slog.New(slog.NewTextHandler(p.logs, nil))
	env.runner.Git.RunWithEnv = func(
		ctx context.Context, dir string, extra []string, args ...string,
	) ([]byte, error) {
		p.mu.Lock()
		p.args = append(p.args, args)
		p.envs = append(p.envs, extra)
		p.mu.Unlock()
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), extra...)
		return cmd.CombinedOutput()
	}
	return p
}

func (p *publishing) remoteBranch(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "-C", p.remote, "rev-parse", "--verify", "-q",
		"refs/heads/"+branch).CombinedOutput()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func TestAJobThatPassesTheChecksIsPushedAndGetsItsPullRequest(t *testing.T) {
	t.Parallel()
	p := newPublishing(t,
		writes("Fix the login redirect\n\nChanged the handler."+allPass, 0))

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	got := p.api.done()[0]
	assert.True(t, got.succeeded)
	assert.Equal(t, "https://github.com/xdoubleu/tools.xdoubleu.com/pull/7", got.prURL)
	assert.NotEmpty(t, p.remoteBranch(t), "the branch reached the remote")

	require.Len(t, p.gh.opened, 1)
	pr := p.gh.opened[0]
	assert.Equal(t, "xdoubleu", pr.Owner)
	assert.Equal(t, "tools.xdoubleu.com", pr.Repo)
	assert.Equal(t, branch, pr.Head)
	assert.Equal(t, "main", pr.Base)
	assert.Equal(t, "Fix the login redirect", pr.Title)
	assert.Contains(t, pr.Body, "Changed the handler.")
	assert.Contains(t, pr.Body, "task `"+taskID+"`")
	assert.Contains(t, pr.Body, "https://tools.example.com/factory")
	assert.Equal(t, []string{pushToken}, p.gh.tokens)

	// The review copy is gone.
	assert.NoDirExists(t, filepath.Join(p.dir, "reviews", jobID+".git"))
}

func TestThePushTokenIsInTheEnvironmentAndNeverInArgv(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, writes("done"+allPass, 0))
	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, p.args, 1, "one push")
	for _, a := range p.args[0] {
		assert.NotContains(t, a, pushToken)
	}
	assert.Equal(t, "push", p.args[0][4])
	assert.Contains(t, joined(p.envs[0]), "GIT_CONFIG_GLOBAL=/dev/null",
		"the Mac's own git config is off for the push")
	assert.Contains(t, joined(p.envs[0]), "GIT_CONFIG_SYSTEM=/dev/null")
	assert.NotContains(t, p.args[0], "--force")
	assert.NotContains(t, p.args[0], "-f")
	assert.Contains(t, p.args[0], "--no-verify")
	assert.Contains(t, p.args[0], "credential.helper=")

	joined := strings.Join(p.envs[0], "\n")
	assert.Contains(t, joined, "GIT_CONFIG_KEY_0=http.extraHeader")
	assert.Contains(t, joined, "GIT_TERMINAL_PROMPT=0")
	assert.Equal(t, strings.Join(jobloop.PushEnvForTest(pushToken), "\n"), joined)
	assert.NotContains(t, p.logs.String(), pushToken)
}

const allPass = "\n\nChecks: lint=pass, test=pass, docs=pass"

func TestNoPullRequestUnlessEveryCheckPassed(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ outcome, why string }{
		"missing": {"Did it.", "no `Checks:` line"},
		"failed":  {"Did it.\n\nChecks: lint=pass, test=fail", "test fail"},
		"real fail": {"Did it.\n\nChecks: lint=pass, test=fail (my change broke it)",
			"test fail"},
		"partly sandbox": {"Did it.\n\nChecks: web=not run (no node_modules), test=fail",
			"test fail"},
		"malformed": {"Did it.\n\nChecks: all good", "malformed"},
	} {
		p := newPublishing(t, writes(tc.outcome, 0))
		_, err := p.runner.Next(context.Background())
		require.NoError(t, err, name)
		got := p.api.done()[0]
		assert.Empty(t, got.prURL, name)
		assert.Empty(t, p.gh.opened, name)
		assert.Contains(t, got.outcome, "Not published: ", name)
		assert.Contains(t, got.outcome, tc.why, name)
	}
}

func TestSandboxOnlyGapsOpenAnArmedPullRequest(t *testing.T) {
	t.Parallel()
	for name, outcome := range map[string]string{
		"not run": "Did it.\n\nChecks: lint=pass, web=not run (no node_modules)",
		"sandbox fail": "Did it.\n\nChecks: lint=pass, " +
			"test=fail (also fails without my change: no database)",
	} {
		p := newPublishing(t, writes(outcome, 0))
		_, err := p.runner.Next(context.Background())
		require.NoError(t, err, name)
		got := p.api.done()[0]
		assert.Equal(t, p.gh.url, got.prURL, name)
		assert.True(t, got.succeeded, name)
		require.Len(t, p.gh.opened, 1, name)
		assert.Contains(t, p.gh.opened[0].Body, "CI is the gate", name)
		assert.False(t, p.gh.opened[0].Draft, name)
		assert.False(t, p.gh.opened[0].NoAutoMerge, name)
	}
}

func TestAPullRequestThatCannotBePushedLeavesTheWorkOnTheMac(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, writes("Did it.\n\nChecks: web=not run", 0))
	p.api.pushToken, p.api.pushErr = "", errors.New("boom")

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	got := p.api.done()[0]
	assert.Empty(t, got.prURL)
	assert.Contains(t, got.outcome, "Not published: could not get a push token")
	assert.Empty(t, p.gh.opened)
}

func TestWithoutAGitHubClientNothingIsAskedOrPushed(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writes("done"+allPass, 0), newJob())
	env.api.pushToken = pushToken
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.Zero(t, env.api.tokenAsks)
	got := env.api.done()[0]
	assert.True(t, got.succeeded)
	assert.Empty(t, got.prURL)
}

func TestAJobThatFailsTheChecksAsksForNoToken(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, agentDoes("done", func(string) {}))
	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)
	assert.Zero(t, p.api.tokenAsks)
	assert.Empty(t, p.gh.opened)
	assert.False(t, p.api.done()[0].succeeded)
}

func TestAServerThatCannotPushLeavesTheWorkOnTheMac(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		err   error
		token string
		want  string
	}{
		"not set up": {
			err:   &jobloop.Error{Code: "failed_precondition", Message: "x"},
			token: "", want: "pushing is not set up",
		},
		"a failure": {
			err: errors.New("boom"), token: "", want: "could not get a push token",
		},
		"no token": {err: nil, token: "", want: "could not get a push token"},
	}
	for name, tc := range cases {
		p := newPublishing(t, writes("Did it."+allPass, 0))
		p.api.pushToken, p.api.pushErr = tc.token, tc.err

		_, err := p.runner.Next(context.Background())
		require.NoError(t, err, name)

		got := p.api.done()[0]
		assert.True(t, got.succeeded, name+": the agent's work is fine")
		assert.Empty(t, got.prURL, name)
		assert.Contains(t, got.outcome, "Not published: "+tc.want, name)
		assert.Contains(t, got.outcome, "Did it.", name)
		assert.Empty(t, p.remoteBranch(t), name)
		assert.Empty(t, p.gh.opened, name)
	}
}

func TestABranchThatAlreadyHoldsEarlierWorkOnGitHubIsFastForwarded(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, func(
		ctx context.Context, spec jobloop.SandboxSpec,
	) (int, error) {
		commitFile(spec.CloneDir, "mine.txt", "y")
		return writes("Did it."+allPass, 0)(ctx, spec)
	})
	// Someone (an earlier job) already put different work on the branch.
	other := filepath.Join(t.TempDir(), "other")
	require.NoError(t, os.MkdirAll(other, 0o755))
	gitIn(t, other, "clone", p.remote, ".")
	gitIn(t, other, "checkout", "-b", branch)
	require.NoError(
		t,
		os.WriteFile(filepath.Join(other, "theirs.txt"), []byte("x"), 0o644),
	)
	gitIn(t, other, "add", ".")
	gitIn(t, other, "commit", "-m", "theirs")
	gitIn(t, other, "push", "origin", branch)
	before := p.remoteBranch(t)
	require.NotEmpty(t, before)

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	got := p.api.done()[0]
	assert.True(t, got.succeeded, got.outcome)
	assert.NotEmpty(t, got.prURL)
	assert.NotEqual(t, before, p.remoteBranch(t))
	assert.Equal(t, before, gitIn(t, p.remote, "merge-base", before, p.remoteBranch(t)),
		"the push built on the earlier work")
	require.Len(t, p.gh.opened, 1)
}

func TestAPullRequestThatCannotBeOpenedIsSaidSoAndTheTokenStaysOut(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, writes("Did it."+allPass, 0))
	p.gh.url, p.gh.err = "", errors.New("open a pull request: status 500 "+pushToken)

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	got := p.api.done()[0]
	assert.True(t, got.succeeded)
	assert.Empty(t, got.prURL)
	assert.Contains(t, got.outcome, "the branch was pushed, but its pull request")
	assert.NotContains(t, got.outcome, pushToken)
	assert.NotContains(t, p.logs.String(), pushToken, "scrubbed from the log too")
	assert.NotEmpty(t, p.remoteBranch(t))
}

func TestPushOutputThatEchoesTheTokenIsScrubbed(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, writes("Did it."+allPass, 0))
	p.runner.Git.RunWithEnv = func(
		context.Context, string, []string, ...string,
	) ([]byte, error) {
		return []byte("fatal: could not read from " + pushToken), errors.New("exit 128")
	}
	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)
	assert.NotContains(t, p.logs.String(), pushToken)
	assert.NotContains(t, p.api.done()[0].outcome, pushToken)
}

func TestScrubRemovesTheTokenAndItsBasicAuthForm(t *testing.T) {
	t.Parallel()
	assert.Equal(
		t,
		"a [redacted] b",
		jobloop.ScrubForTest("a tok-abcdef-123 b", "tok-abcdef-123"),
	)
	header := strings.Join(jobloop.PushEnvForTest("tok-abcdef-123"), " ")
	basic := header[strings.Index(header, "basic ")+len("basic "):]
	assert.Equal(t, "x [redacted]", jobloop.ScrubForTest("x "+basic, "tok-abcdef-123"))
	assert.Equal(t, "plain", jobloop.ScrubForTest("plain", ""))
}

func TestPullRequestTextTakesTheTitleFromTheFirstLine(t *testing.T) {
	t.Parallel()
	job := &jobloop.ClaimedJob{
		Routine: "",
		Review:  &jobloop.ReviewDecision{HumanReview: false, Reviewer: ""},
		RepoID:  "",
		ID:      "job-1", TaskID: "task-1", Branch: "agent/x",
		RepoOwner: "", RepoName: "", DefaultBranch: "", Prompt: "", TimeLimitMinutes: 0,
		MCPClientID: "", MCPClientSecret: "",
		ResumeSessionID: "",
	}
	for name, tc := range map[string]struct{ outcome, title string }{
		"plain":            {"Fix it\n\nbody", "Fix it"},
		"labelled":         {"PR title: Fix it\n\nbody", "Fix it"},
		"labelled lower":   {"pr title : Fix it", "Fix it"},
		"heading":          {"## Fix it\nbody", "Fix it"},
		"labelled heading": {"# Title: Fix it\nbody", "Fix it"},
		"quoted":           {"\"Fix it\"", "Fix it"},
		"blank first":      {"\n\n  Fix it  \nbody", "Fix it"},
		"spaces":           {"Fix    the   it", "Fix the it"},
		"empty":            {"", "Factory job on agent/x"},
		"only a label":     {"PR title:", "Factory job on agent/x"},
	} {
		title, body := jobloop.PullRequestTextForTest(tc.outcome, job, "")
		assert.Equal(t, tc.title, title, name)
		assert.Contains(t, body, "task `task-1` (job `job-1`)", name)
		assert.NotContains(t, body, "Board:", name+": no server address, no link")
	}

	long := strings.Repeat("é", 300)
	title, _ := jobloop.PullRequestTextForTest(long, job, "")
	assert.Len(t, []rune(title), 200)

	_, body := jobloop.PullRequestTextForTest(
		strings.Repeat("x", 70000), job, "https://s/",
	)
	assert.Less(t, len([]rune(body)), 60500)
	assert.Contains(t, body, "…")
	assert.Contains(t, body, "Board: https://s/factory")
}

func TestTheGitHubClientOpensAPullRequest(t *testing.T) {
	t.Parallel()
	var got map[string]any
	srv := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "POST", r.Method)
			assert.Equal(t, "/repos/xdoubleu/tools.xdoubleu.com/pulls", r.URL.Path)
			assert.Equal(t, "Bearer "+pushToken, r.Header.Get("Authorization"))
			assert.Equal(t, "application/vnd.github+json", r.Header.Get("Accept"))
			assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
			body, _ := io.ReadAll(r.Body)
			require.NoError(t, json.Unmarshal(body, &got))
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"html_url":"https://github.com/o/r/pull/9"}`)
		}),
	)
	t.Cleanup(srv.Close)
	c := &jobloop.GitHubClient{BaseURL: srv.URL, HTTP: srv.Client()}

	url, err := c.OpenPullRequest(t.Context(), pushToken, jobloop.PullRequest{
		Owner: "xdoubleu", Repo: "tools.xdoubleu.com", Head: "agent/x", Base: "main",
		Title: "T", Body: "B", NoAutoMerge: false, Draft: false, Reviewer: "",
	})
	require.NoError(t, err)
	assert.Equal(t, "https://github.com/o/r/pull/9", url)
	assert.Equal(t, map[string]any{
		"title": "T", "head": "agent/x", "base": "main", "body": "B",
		"maintainer_can_modify": false, "draft": false,
	}, got)
}

func TestTheGitHubClientReusesTheOpenPullRequestOfABranch(t *testing.T) {
	t.Parallel()
	var listed string
	srv := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = io.WriteString(
					w,
					`{"message":"Validation Failed","errors":`+
						`[{"message":"A pull request already exists for o:agent/x."}]}`,
				)
				return
			}
			listed = r.URL.RawQuery
			_, _ = io.WriteString(w, `[{"html_url":"https://github.com/o/r/pull/3"}]`)
		}),
	)
	t.Cleanup(srv.Close)
	c := &jobloop.GitHubClient{BaseURL: srv.URL, HTTP: srv.Client()}

	url, err := c.OpenPullRequest(t.Context(), "t", jobloop.PullRequest{
		Owner: "o", Repo: "r", Head: "agent/x", Base: "main", Title: "", Body: "",
		NoAutoMerge: false, Draft: false, Reviewer: "",
	})
	require.NoError(t, err)
	assert.Equal(t, "https://github.com/o/r/pull/3", url)
	assert.Equal(t, "head=o%3Aagent%2Fx&per_page=1&state=open", listed)
}

// graphQLServer answers pull request creation (or "already exists" plus a listing)
// with a node id, and records the auto-merge mutation sent to /graphql.
func graphQLServer(
	t *testing.T,
	exists bool,
	graphQLAnswer string,
) (*jobloop.GitHubClient, *string) {
	t.Helper()
	var mutation string
	srv := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/graphql":
				assert.Equal(t, "Bearer t", r.Header.Get("Authorization"))
				raw, _ := io.ReadAll(r.Body)
				mutation = string(raw)
				_, _ = io.WriteString(w, graphQLAnswer)
			case r.Method == http.MethodPost && exists:
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = io.WriteString(w, `{"errors":[{"message":"A pull request already exists"}]}`)
			case r.Method == http.MethodPost:
				w.WriteHeader(http.StatusCreated)
				_, _ = io.WriteString(w,
					`{"html_url":"https://github.com/o/r/pull/9","node_id":"PR_9"}`)
			default:
				_, _ = io.WriteString(w,
					`[{"html_url":"https://github.com/o/r/pull/3","node_id":"PR_3"}]`)
			}
		}),
	)
	t.Cleanup(srv.Close)
	return &jobloop.GitHubClient{BaseURL: srv.URL, HTTP: srv.Client()}, &mutation
}

func TestTheGitHubClientArmsSquashAutoMergeOnTheNewPullRequest(t *testing.T) {
	t.Parallel()
	c, mutation := graphQLServer(t, false, `{"data":{}}`)

	url, err := c.OpenPullRequest(t.Context(), "t", jobloop.PullRequest{
		Owner: "o", Repo: "r", Head: "agent/x", Base: "main", Title: "", Body: "",
		NoAutoMerge: false, Draft: false, Reviewer: "",
	})

	require.NoError(t, err)
	assert.Equal(t, "https://github.com/o/r/pull/9", url)
	assert.Contains(t, *mutation, "enablePullRequestAutoMerge")
	assert.Contains(t, *mutation, "SQUASH")
	assert.Contains(t, *mutation, `"id":"PR_9"`)
}

func TestAJobThatPassedTakesTheDraftOfAnEarlierTimedOutJobOutOfDraft(t *testing.T) {
	t.Parallel()
	var mutations []string
	srv := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/graphql":
				raw, _ := io.ReadAll(r.Body)
				mutations = append(mutations, string(raw))
				_, _ = io.WriteString(w, `{"data":{}}`)
			case r.Method == http.MethodPost:
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = io.WriteString(w, `{"errors":[{"message":"A pull request already exists"}]}`)
			default:
				_, _ = io.WriteString(w,
					`[{"html_url":"https://github.com/o/r/pull/3","node_id":"PR_3","draft":true}]`)
			}
		}),
	)
	t.Cleanup(srv.Close)
	c := &jobloop.GitHubClient{BaseURL: srv.URL, HTTP: srv.Client()}
	open := func(draft bool) {
		_, err := c.OpenPullRequest(t.Context(), "t", jobloop.PullRequest{
			Owner: "o", Repo: "r", Head: "agent/x", Base: "main", Title: "", Body: "",
			NoAutoMerge: false, Draft: draft, Reviewer: "",
		})
		require.NoError(t, err)
	}

	open(true)
	require.Len(t, mutations, 1, "a job that is itself a draft leaves the draft")
	assert.Contains(t, mutations[0], "enablePullRequestAutoMerge")

	mutations = nil
	open(false)
	require.Len(t, mutations, 2)
	assert.Contains(t, mutations[0], "markPullRequestReadyForReview")
	assert.Contains(t, mutations[1], "enablePullRequestAutoMerge")
}

func TestTheGitHubClientLeavesAutoMergeOffWhenAReviewIsRequired(t *testing.T) {
	t.Parallel()
	for _, exists := range []bool{false, true} {
		c, mutation := graphQLServer(t, exists, `{"data":{}}`)

		url, err := c.OpenPullRequest(t.Context(), "t", jobloop.PullRequest{
			Owner: "o", Repo: "r", Head: "agent/x", Base: "main", Title: "", Body: "",
			NoAutoMerge: true, Draft: false, Reviewer: "",
		})

		require.NoError(t, err)
		assert.NotEmpty(t, url)
		assert.Empty(t, *mutation, "no auto-merge mutation is sent")
	}
}

func TestARepoRequiringReviewGetsItsPullRequestWithoutAutoMerge(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, writes("Fix the login redirect"+allPass, 0))
	p.api.jobs[0].Review = &jobloop.ReviewDecision{
		HumanReview: true, Reviewer: "xdoubleu",
	}

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, p.gh.opened, 1)
	assert.True(t, p.gh.opened[0].NoAutoMerge)
	assert.Equal(t, "xdoubleu", p.gh.opened[0].Reviewer)
}

// reviewServer answers pull request creation (or "already exists" plus a listing)
// and records the body sent to the requested_reviewers endpoint.
func reviewServer(t *testing.T, exists bool) (*jobloop.GitHubClient, *string) {
	t.Helper()
	var requested string
	srv := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case strings.HasSuffix(r.URL.Path, "/requested_reviewers"):
				raw, _ := io.ReadAll(r.Body)
				requested = r.URL.Path + " " + string(raw)
				w.WriteHeader(http.StatusCreated)
				_, _ = io.WriteString(w, `{}`)
			case r.URL.Path == "/graphql":
				_, _ = io.WriteString(w, `{"data":{}}`)
			case r.Method == http.MethodPost && exists:
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = io.WriteString(w, `{"errors":[{"message":"A pull request already exists"}]}`)
			case r.Method == http.MethodPost:
				w.WriteHeader(http.StatusCreated)
				_, _ = io.WriteString(w,
					`{"html_url":"https://github.com/o/r/pull/9","node_id":"PR_9","number":9}`)
			default:
				_, _ = io.WriteString(w,
					`[{"html_url":"https://github.com/o/r/pull/3","node_id":"PR_3","number":3}]`)
			}
		}),
	)
	t.Cleanup(srv.Close)
	return &jobloop.GitHubClient{BaseURL: srv.URL, HTTP: srv.Client()}, &requested
}

func TestTheGitHubClientRequestsTheOwnersReview(t *testing.T) {
	t.Parallel()
	for exists, number := range map[bool]string{false: "9", true: "3"} {
		c, requested := reviewServer(t, exists)

		_, err := c.OpenPullRequest(t.Context(), "t", jobloop.PullRequest{
			Owner: "o", Repo: "r", Head: "agent/x", Base: "main", Title: "", Body: "",
			NoAutoMerge: true, Draft: false, Reviewer: "o",
		})

		require.NoError(t, err)
		assert.Equal(t,
			"/repos/o/r/pulls/"+number+`/requested_reviewers {"reviewers":["o"]}`,
			*requested)
	}
}

func TestTheGitHubClientRequestsNoReviewWithoutAReviewer(t *testing.T) {
	t.Parallel()
	c, requested := reviewServer(t, false)

	_, err := c.OpenPullRequest(t.Context(), "t", jobloop.PullRequest{
		Owner: "o", Repo: "r", Head: "agent/x", Base: "main", Title: "", Body: "",
		NoAutoMerge: false, Draft: false, Reviewer: "",
	})

	require.NoError(t, err)
	assert.Empty(t, *requested)
}

func TestARepoWithAutoMergeAsksNobodyToReview(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, writes("Fix the login redirect"+allPass, 0))

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, p.gh.opened, 1)
	assert.False(t, p.gh.opened[0].NoAutoMerge)
	assert.Empty(t, p.gh.opened[0].Reviewer)
}

func TestTheGitHubClientArmsAutoMergeOnTheExistingPullRequestToo(t *testing.T) {
	t.Parallel()
	c, mutation := graphQLServer(t, true, `{"data":{}}`)

	url, err := c.OpenPullRequest(t.Context(), "t", jobloop.PullRequest{
		Owner: "o", Repo: "r", Head: "agent/x", Base: "main", Title: "", Body: "",
		NoAutoMerge: false, Draft: false, Reviewer: "",
	})

	require.NoError(t, err)
	assert.Equal(t, "https://github.com/o/r/pull/3", url)
	assert.Contains(t, *mutation, `"id":"PR_3"`)
}

func TestARefusedAutoMergeStillReturnsThePullRequest(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]string{
		"graphql error": `{"errors":[{"message":"Auto merge is not allowed"}]}`,
		"not json":      `nope`,
	} {
		c, mutation := graphQLServer(t, false, answer)

		url, err := c.OpenPullRequest(t.Context(), "t", jobloop.PullRequest{
			Owner: "o", Repo: "r", Head: "agent/x", Base: "main", Title: "", Body: "",
			NoAutoMerge: false, Draft: false, Reviewer: "",
		})

		require.NoError(t, err, name)
		assert.Equal(t, "https://github.com/o/r/pull/9", url, name)
		assert.NotEmpty(t, *mutation, name)
	}
}

func TestTheGitHubClientFailsWithoutLeakingGitHubsText(t *testing.T) {
	t.Parallel()
	answer := func(status int, body string) *jobloop.GitHubClient {
		srv := httptest.NewServer(
			http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				_, _ = io.WriteString(w, body)
			}),
		)
		t.Cleanup(srv.Close)
		return &jobloop.GitHubClient{BaseURL: srv.URL, HTTP: srv.Client()}
	}
	pr := jobloop.PullRequest{
		Owner: "o", Repo: "r", Head: "h", Base: "b", Title: "", Body: "",
		NoAutoMerge: false, Draft: false, Reviewer: "",
	}

	_, err := answer(http.StatusForbidden, `{"message":"secret detail"}`).
		OpenPullRequest(t.Context(), "t", pr)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "secret detail")
	assert.Contains(t, err.Error(), "status 403")

	// 422 for another reason is just a failure.
	_, err = answer(http.StatusUnprocessableEntity, `{"message":"No commits between"}`).
		OpenPullRequest(t.Context(), "t", pr)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "No commits")

	for name, c := range map[string]*jobloop.GitHubClient{
		"not json":     answer(http.StatusCreated, `nope`),
		"no address":   answer(http.StatusCreated, `{}`),
		"unreachable":  {BaseURL: "http://127.0.0.1:1", HTTP: http.DefaultClient},
		"bad base URL": {BaseURL: "://", HTTP: http.DefaultClient},
	} {
		_, err = c.OpenPullRequest(t.Context(), "t", pr)
		assert.Error(t, err, name)
	}

	// The open pull request can't be found after "already exists".
	exists := `{"errors":[{"message":"A pull request already exists"}]}`
	srv := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = io.WriteString(w, exists)
				return
			}
			_, _ = io.WriteString(w, `[]`)
		}),
	)
	t.Cleanup(srv.Close)
	_, err = (&jobloop.GitHubClient{BaseURL: srv.URL, HTTP: srv.Client()}).
		OpenPullRequest(t.Context(), "t", pr)
	require.ErrorContains(t, err, "none found")

	broken := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = io.WriteString(w, exists)
				return
			}
			w.WriteHeader(http.StatusBadGateway)
		}),
	)
	t.Cleanup(broken.Close)
	_, err = (&jobloop.GitHubClient{BaseURL: broken.URL, HTTP: broken.Client()}).
		OpenPullRequest(t.Context(), "t", pr)
	require.ErrorContains(t, err, "find the open pull request")
}

func TestNewGitHubClientTalksToGitHub(t *testing.T) {
	t.Parallel()
	c := jobloop.NewGitHubClient()
	assert.Equal(t, "https://api.github.com", c.BaseURL)
	assert.NotNil(t, c.HTTP)
}

func TestAJobIsPushedByTheRealGitToo(t *testing.T) {
	t.Parallel()
	// No test hook: the push runs git itself, with the token in its environment.
	env := newEnv(t, writes("Real push"+allPass, 0), newJob())
	gh := &fakeGitHub{
		mu: sync.Mutex{}, opened: nil, tokens: nil, err: nil, failFirst: 0,
		statuses: nil, reads: 0, head: nil, onRead: nil, statusErrs: 0,
		commitStatuses: nil, statusPostErr: nil, merged: "", mergedErr: nil,
		url: "https://github.com/xdoubleu/tools.xdoubleu.com/pull/8",
	}
	env.api.pushToken = pushToken
	env.runner.GitHub = gh

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.Equal(t, "https://github.com/xdoubleu/tools.xdoubleu.com/pull/8", got.prURL)
	out, err := exec.Command("git", "-C", env.remote, "rev-parse", "--verify", "-q",
		"refs/heads/"+branch).CombinedOutput()
	require.NoError(t, err, string(out))
}

func joined(env []string) string { return strings.Join(env, "\n") }

func TestATransientTokenFailureIsRetriedButAFinalOneIsNot(t *testing.T) {
	t.Parallel()
	// Fails twice, then the third try works.
	p := newPublishing(t, writes("Did it."+allPass, 0))
	calls := 0
	p.api.pushHook = func() (string, error) {
		calls++
		if calls < 3 {
			return "", &jobloop.Error{Code: "unavailable", Message: "retry"}
		}
		return pushToken, nil
	}
	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)
	assert.GreaterOrEqual(t, calls, 3)
	assert.NotEmpty(t, p.api.done()[0].prURL)

	// Always unavailable: five tries on each of two attempts (the second fails
	// the same way with no new commit), then the work stays on the Mac.
	p = newPublishing(t, writes("Did it."+allPass, 0))
	p.api.pushErr, p.api.pushToken = &jobloop.Error{Code: "unavailable", Message: "x"}, ""
	_, err = p.runner.Next(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 10, p.api.tokenAsks)
	assert.Contains(t, p.api.done()[0].outcome, "could not get a push token")

	// Not set up is final: asked once.
	p = newPublishing(t, writes("Did it."+allPass, 0))
	p.api.pushErr = &jobloop.Error{Code: "failed_precondition", Message: "x"}
	_, err = p.runner.Next(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, p.api.tokenAsks)
}

func TestATransientPullRequestFailureIsRetriedAfterThePush(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, writes("Did it."+allPass, 0))
	p.gh.err, p.gh.failFirst = errors.New("status 502"), 2

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	assert.Len(t, p.gh.opened, 3)
	assert.NotEmpty(t, p.api.done()[0].prURL)
	assert.Len(t, p.args, 1, "the branch is pushed once, not once per try")
}

func TestAStoppedRunnerDoesNotWaitOutItsRetries(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, writes("Did it."+allPass, 0))
	p.runner.PublishRetry = time.Hour
	p.api.pushErr = errors.New("down")
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)

	done := make(chan struct{})
	go func() {
		_, _ = p.runner.Next(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the runner kept waiting between tries after it was stopped")
	}
}

func TestAPullRequestTitleLabelWinsWhereverItIs(t *testing.T) {
	t.Parallel()
	job := &jobloop.ClaimedJob{
		Routine: "",
		Review:  &jobloop.ReviewDecision{HumanReview: false, Reviewer: ""},
		RepoID:  "",
		ID:      "j", TaskID: "t", Branch: "agent/x", RepoOwner: "", RepoName: "",
		DefaultBranch: "", Prompt: "",
		TimeLimitMinutes: 0, MCPClientID: "", MCPClientSecret: "",
		ResumeSessionID: "",
	}
	title, _ := jobloop.PullRequestTextForTest(
		"Summary of the work\n\nI did a lot.\n\nPR title: Fix the redirect\nmore", job, "")
	assert.Equal(t, "Fix the redirect", title)

	// A bare "Title:" is not a label; the first line still is the title.
	title, _ = jobloop.PullRequestTextForTest("First line\nTitle: other", job, "")
	assert.Equal(t, "First line", title)
}

func TestMentionsAndClosingKeywordsInAgentTextAreDefused(t *testing.T) {
	t.Parallel()
	z := "\u200b"
	for name, tc := range map[string]struct{ in, out string }{
		"mention":          {"ping @someone now", "ping @" + z + "someone now"},
		"mention at start": {"@someone hi", "@" + z + "someone hi"},
		"team":             {"cc @org/team", "cc @" + z + "org/team"},
		"email":            {"mail me@example.com", "mail me@example.com"},
		"in code":          {"`@decorator`", "`@decorator`"},
		"closes":           {"Closes #12", "Closes " + z + "#12"},
		"fixes lower": {
			"fixes #3 and Resolved: other/repo#4",
			"fixes " + z + "#3 and Resolved: " + z + "other/repo#4",
		},
		"closing url": {
			"Fixes https://github.com/o/r/issues/9",
			"Fixes " + z + "https://github.com/o/r/issues/9",
		},
		"plain reference": {"see #12", "see #12"},
		"not a keyword":   {"prefixes #12", "prefixes #12"},
		"nothing":         {"plain text", "plain text"},
	} {
		assert.Equal(t, tc.out, jobloop.NeutralizeForTest(tc.in), name)
	}

	// And it reaches the pull request's body.
	job := &jobloop.ClaimedJob{
		Routine: "",
		Review:  &jobloop.ReviewDecision{HumanReview: false, Reviewer: ""},
		RepoID:  "",
		ID:      "j", TaskID: "t", Branch: "agent/x", RepoOwner: "", RepoName: "",
		DefaultBranch: "", Prompt: "",
		TimeLimitMinutes: 0, MCPClientID: "", MCPClientSecret: "",
		ResumeSessionID: "",
	}
	_, body := jobloop.PullRequestTextForTest("Title\n\nFixes #1, cc @bob", job, "")
	assert.NotContains(t, body, "Fixes #1")
	assert.NotContains(t, body, "@bob")
}

func TestAHostileGlobalGitConfigDoesNotRedirectThePush(t *testing.T) {
	// The Mac's ~/.gitconfig rewrites the remote to somewhere that does not exist,
	// as `url.<ssh>.insteadOf` would. It appears only after the agent has run, so
	// the clone is unaffected and the push alone must ignore it.
	home := t.TempDir()
	var remote string
	sandbox := func(ctx context.Context, spec jobloop.SandboxSpec) (int, error) {
		code, err := writes("Real push"+allPass, 0)(ctx, spec)
		rewrite := "[url \"/nonexistent-elsewhere/\"]\n\tinsteadOf = " + remote + "\n"
		require.NoError(t,
			os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(rewrite), 0o600))
		t.Setenv("HOME", home)
		return code, err
	}
	env := newEnv(t, sandbox, newJob())
	remote = env.remote
	env.api.pushToken = pushToken
	env.runner.GitHub = &fakeGitHub{
		mu: sync.Mutex{}, opened: nil, tokens: nil, err: nil, failFirst: 0,
		statuses: nil, reads: 0, head: nil, onRead: nil, statusErrs: 0,
		commitStatuses: nil, statusPostErr: nil, merged: "", mergedErr: nil,
		url: "https://github.com/xdoubleu/tools.xdoubleu.com/pull/8",
	}

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	assert.NotEmpty(t, env.api.done()[0].prURL, env.api.done()[0].outcome)
	out, err := exec.Command("git", "-C", env.remote, "rev-parse", "--verify", "-q",
		"refs/heads/"+branch).CombinedOutput()
	require.NoError(t, err, string(out))
}

func TestThePushTokenNeverReachesTheVM(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, writes("done"+allPass, 0))
	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)
	require.NotEmpty(t, p.gh.opened, "the job was pushed with the token")

	require.NotEmpty(t, p.sandbox.specs)
	for _, spec := range p.sandbox.specs {
		for k, v := range spec.Env {
			assert.NotContains(t, k+"="+v, pushToken)
		}
		for _, m := range spec.Mounts {
			assert.NotContains(t, m.Source+m.Target, pushToken)
		}
		assert.NotContains(t, strings.Join(spec.Command, " "), pushToken)
		assert.NotContains(t, spec.Stdin, pushToken)
		assert.NotContains(t, spec.CloneDir+spec.OutcomeDir+spec.SessionDir, pushToken)
	}
}

func TestATimedOutJobPushesItsBranchAndOpensNoPullRequest(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, func(
		ctx context.Context, spec jobloop.SandboxSpec,
	) (int, error) {
		commitFile(spec.CloneDir, "partial.txt", "half")
		<-ctx.Done()
		return 0, ctx.Err()
	})
	p.api.jobs[0].TimeLimitMinutes = 1
	p.runner.Minute = 100 * time.Millisecond

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	got := p.api.done()[0]
	assert.False(t, got.succeeded)
	assert.Empty(t, got.prURL, "partial work gets no pull request")
	assert.Contains(t, got.outcome, "Timed out after 1 minutes")
	assert.Contains(t, got.outcome, "without a pull request")
	assert.NotEmpty(t, p.remoteBranch(t))
	assert.Empty(t, p.gh.opened)
}

func TestATimedOutJobWithNoCommitsOpensNoPullRequest(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, func(ctx context.Context, _ jobloop.SandboxSpec) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	})
	p.api.jobs[0].TimeLimitMinutes = 1
	p.runner.Minute = 100 * time.Millisecond

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	got := p.api.done()[0]
	assert.Empty(t, got.prURL)
	assert.Empty(t, p.gh.opened)
}

func TestAClaimWithoutAReviewDecisionIsHeldForAPerson(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, writes("Fix the login redirect"+allPass, 0))
	p.api.jobs[0].Review = nil

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, p.gh.opened, 1)
	assert.True(t, p.gh.opened[0].NoAutoMerge)
	assert.Empty(t, p.gh.opened[0].Reviewer)
}
