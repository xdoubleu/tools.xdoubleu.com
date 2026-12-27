package jobloop_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

// withMakeCI answers `make ci` with output and code (err when it cannot run) and
// every other run as the agent.
func withMakeCI(
	agent func(context.Context, jobloop.SandboxSpec) (int, error),
	output string, code int, err error,
) func(context.Context, jobloop.SandboxSpec) (int, error) {
	return func(ctx context.Context, spec jobloop.SandboxSpec) (int, error) {
		if len(spec.Command) == 3 && strings.Contains(spec.Command[2], "make ci") {
			_, _ = io.WriteString(spec.Log, output)
			return code, err
		}
		return agent(ctx, spec)
	}
}

// withReport answers the read of scripts/ci.sh's JSON report.
func withReport(
	agent func(context.Context, jobloop.SandboxSpec) (int, error), report string,
) func(context.Context, jobloop.SandboxSpec) (int, error) {
	return func(ctx context.Context, spec jobloop.SandboxSpec) (int, error) {
		if len(spec.Command) == 3 && strings.Contains(spec.Command[2], "ci-report.json") {
			_, _ = io.WriteString(spec.Log, report)
			return 0, nil
		}
		return agent(ctx, spec)
	}
}

func localCIJob(t *testing.T, output string, code int, err error) *publishing {
	t.Helper()
	p := newPublishing(t, withMakeCI(writes("Did it"+allPass, 0), output, code, err))
	p.runner.LocalCI = true
	return p
}

func TestLocalCIPostsASuccessStatusOnTheHead(t *testing.T) {
	t.Parallel()
	p := localCIJob(t, "==> lint\nok\n==> test\nok\n", 0, nil)
	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, p.gh.commitStatuses, 2)
	assert.Equal(t, "pending", p.gh.commitStatuses[0].State)
	s := p.gh.commitStatuses[1]
	assert.Equal(t, "success", s.State)
	assert.Equal(t, "local-ci", s.Context)
	assert.Equal(t, "make ci passed: lint, test", s.Description)
	assert.Equal(t, "https://tools.example.com/factory", s.TargetURL)
	assert.Equal(t, "xdoubleu", s.Owner)
	assert.Equal(t, "tools.xdoubleu.com", s.Repo)
	assert.Equal(t, p.remoteBranch(t), s.SHA)
	assert.True(t, p.api.done()[0].succeeded)
}

func TestLocalCIFailureIsAFailureStatusNotAFailedJob(t *testing.T) {
	t.Parallel()
	longName := strings.Repeat("x", 80)
	p := localCIJob(t, fmt.Sprintf("==> %s\n==> %s\nFAIL\n", longName, longName), 2, nil)
	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, p.gh.commitStatuses, 2)
	s := p.gh.commitStatuses[1]
	assert.Equal(t, "failure", s.State)
	assert.True(t, strings.HasPrefix(s.Description, "make ci failed: "))
	assert.LessOrEqual(t, len(s.Description), 140)
	assert.True(t, p.api.done()[0].succeeded, "the job itself is unaffected")
}

func TestLocalCIFailureNamesTheFailingCheckNotTheSkippedTail(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	out.WriteString("fail api-test (log: /tmp/x)\n")
	for range 200 {
		out.WriteString("skipped build-thing (needs docker)\n")
	}
	report := `{"ok":false,"checks":[` +
		`{"name":"api-test","status":"fail","tail":"--- FAIL: TestX\nboom"},` +
		`{"name":"web-lint","status":"pass","tail":""}]}`
	p := newPublishing(t, withReport(
		withMakeCI(writes("Did it"+allPass, 0), out.String(), 2, nil), report))
	p.runner.LocalCI = true
	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	var lines []string
	for _, e := range p.api.numbered() {
		lines = append(lines, e.Line)
	}
	all := strings.Join(lines, "\n")
	assert.Contains(t, all, "failing: api-test")
	assert.Contains(t, all, "--- FAIL: TestX")
	assert.NotContains(t, all, "skipped build-thing")
}

func TestLocalCIThatCannotRunResolvesThePendingStatusAndKeepsTheJob(t *testing.T) {
	t.Parallel()
	p := localCIJob(t, "", 0, errors.New("no vm"))
	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, p.gh.commitStatuses, 2)
	assert.Equal(t, "pending", p.gh.commitStatuses[0].State)
	assert.Equal(t, "failure", p.gh.commitStatuses[1].State,
		"a pending status must not be left hanging")
	assert.Contains(t, p.logs.String(), "local CI did not run")
	assert.True(t, p.api.done()[0].succeeded)
}

func TestLocalCIIsNotPostedForAPullRequestTheRunnerDidNotProduce(t *testing.T) {
	t.Parallel()
	// A routine job never pushes, so it never reaches here; a branch outside the
	// agent/ prefix must not be claimed either.
	p := localCIJob(t, "ok\n", 0, nil)
	p.api.mu.Lock()
	p.api.jobs[0].Branch = "dependabot/npm_and_yarn/lodash-1.2.3"
	p.api.mu.Unlock()
	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	assert.Empty(t, p.gh.commitStatuses, "never a local-ci for someone else's PR")
}

func TestLocalCIThatCannotPostKeepsTheJob(t *testing.T) {
	t.Parallel()
	p := localCIJob(t, "", 0, nil)
	p.gh.statusPostErr = errors.New("status 403")
	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	assert.Contains(t, p.logs.String(), "could not post the local-ci status")
	assert.True(t, p.api.done()[0].succeeded)
}

func TestLocalCIIsOffUnlessEnabled(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, withMakeCI(writes("Did it"+allPass, 0), "", 0, nil))
	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)
	assert.Empty(t, p.gh.commitStatuses)
}

func TestTheGitHubClientPostsACommitStatus(t *testing.T) {
	t.Parallel()
	var path, auth string
	var body map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter, r *http.Request,
	) {
		path, auth = r.URL.Path, r.Header.Get("Authorization")
		body = map[string]string{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, "{}")
	}))
	defer srv.Close()
	c := &jobloop.GitHubClient{BaseURL: srv.URL, HTTP: srv.Client()}

	err := c.SetCommitStatus(context.Background(), "tok", jobloop.CommitStatus{
		Owner: "o", Repo: "r", SHA: "abc", State: "success", Context: "local-ci",
		Description: "d", TargetURL: "https://x/factory",
	})
	require.NoError(t, err)
	assert.Equal(t, "/repos/o/r/statuses/abc", path)
	assert.Equal(t, "Bearer tok", auth)
	assert.Equal(t, map[string]string{
		"state": "success", "context": "local-ci", "description": "d",
		"target_url": "https://x/factory",
	}, body)

	err = c.SetCommitStatus(context.Background(), "tok", jobloop.CommitStatus{
		Owner: "o", Repo: "r", SHA: "abc", State: "failure", Context: "local-ci",
		Description: "d", TargetURL: "",
	})
	require.NoError(t, err)
	assert.NotContains(t, body, "target_url")
}

func TestTheGitHubClientReportsAStatusRefusal(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter, _ *http.Request,
	) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	c := &jobloop.GitHubClient{BaseURL: srv.URL, HTTP: srv.Client()}
	err := c.SetCommitStatus(context.Background(), "tok", jobloop.CommitStatus{
		Owner: "o", Repo: "r", SHA: "abc", State: "success", Context: "local-ci",
		Description: "", TargetURL: "",
	})
	require.ErrorContains(t, err, "status 403")
}

func TestLocalCINixEvalErrorIsNotJudgedAsACodeFailure(t *testing.T) {
	t.Parallel()
	p := localCIJob(t,
		"error: path '/nix/store/x-source/pkgs/wayland/package.nix' does not exist\n", 1, nil)
	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, p.gh.commitStatuses, 2)
	assert.Equal(t, "make ci did not run: nix eval failed",
		p.gh.commitStatuses[1].Description)
	assert.True(t, p.api.done()[0].succeeded)
}
