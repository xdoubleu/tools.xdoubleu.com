package runner_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

const (
	jobID  = "11111111-2222-3333-4444-555555555555"
	repoID = "66666666-7777-8888-9999-000000000000"
	taskID = "66666666-7777-8888-9999-000000000000"
	branch = "agent/22222222-3333-4444-5555-666666666666-fix-it"
)

// gitIn runs git in dir with a fixed identity, failing the test on error.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git",
		append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com",
			"-c", "init.defaultBranch=main", "-c", "protocol.file.allow=always"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

// newRemote is a bare repo with one commit on main, standing in for GitHub.
func newRemote(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	work := filepath.Join(root, "work")
	require.NoError(t, os.MkdirAll(work, 0o755))
	gitIn(t, work, "init")
	require.NoError(t, os.WriteFile(filepath.Join(work, "README"), []byte("hi"), 0o644))
	gitIn(t, work, "add", ".")
	gitIn(t, work, "commit", "-m", "first")
	bare := filepath.Join(root, "remote.git")
	gitIn(t, root, "clone", "--bare", work, bare)
	return bare
}

type fakeAPI struct {
	mu        sync.Mutex
	jobs      []*runner.ClaimedJob
	claimErr  error
	stop      bool
	checkIns  []string
	completed []completion
	completes chan struct{}
	events    []runner.EventLine
	appendErr error
	batches   int
	// pushToken and pushErr answer GetPushToken; tokenAsks counts the calls.
	pushToken string
	pushErr   error
	tokenAsks int
	// pushHook, when set, answers GetPushToken instead.
	pushHook func() (string, error)
	// claimedHarness and claimedModel record what the last claim asked for.
	claimedHarness string
	claimedModel   string
	// finished answers ListFinishedTasks with the asked ids it contains (or an
	// error); asked records each call's ids.
	finished    []string
	comments    []string
	sleeps      []time.Duration
	finishedErr error
	asked       [][]string
}

type completion struct {
	end       runner.JobEnd
	jobID     string
	succeeded bool
	outcome   string
	session   string
	prURL     string
	limited   bool
	resetsAt  time.Time
	blocked   string
}

func newFakeAPI(jobs ...*runner.ClaimedJob) *fakeAPI {
	return &fakeAPI{
		mu: sync.Mutex{}, jobs: jobs, claimErr: nil, stop: false, checkIns: nil,
		completed: nil, completes: make(chan struct{}, 10),
		events: nil, appendErr: nil, batches: 0,
		pushToken: "", pushErr: nil, tokenAsks: 0, pushHook: nil,
		claimedHarness: "", claimedModel: "",
		finished: nil, finishedErr: nil, asked: nil, comments: nil,
		sleeps: nil,
	}
}

func (f *fakeAPI) ClaimJob(
	_ context.Context, _ string, _ int, harness, model string,
) (*runner.ClaimedJob, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.claimedHarness, f.claimedModel = harness, model
	if f.claimErr != nil {
		return nil, f.claimErr
	}
	if len(f.jobs) == 0 {
		return nil, nil //nolint:nilnil // no job is an answer
	}
	job := f.jobs[0]
	f.jobs = f.jobs[1:]
	return job, nil
}

func (f *fakeAPI) CheckIn(_ context.Context, _, _, session string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checkIns = append(f.checkIns, session)
	return f.stop, nil
}

// AppendJobEvents stores lines like the server: a seq it has is ignored.
func (f *fakeAPI) AppendJobEvents(
	_ context.Context, _, _ string, lines []runner.EventLine,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.batches++
	if f.appendErr != nil {
		return f.appendErr
	}
	for _, l := range lines {
		seen := func(e runner.EventLine) bool { return e.Seq == l.Seq }
		if !slices.ContainsFunc(f.events, seen) {
			f.events = append(f.events, l)
		}
	}
	return nil
}

func (f *fakeAPI) numbered() []runner.EventLine {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]runner.EventLine(nil), f.events...)
}

func (f *fakeAPI) logged() []string {
	lines := []string{}
	for _, e := range f.numbered() {
		lines = append(lines, e.Line)
	}
	return lines
}

func (f *fakeAPI) GetPushToken(context.Context, string, string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokenAsks++
	if f.pushHook != nil {
		return f.pushHook()
	}
	return f.pushToken, f.pushErr
}

func (f *fakeAPI) ListFinishedTasks(
	_ context.Context, _ string, ids []string,
) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, append([]string(nil), ids...))
	return f.finished, f.finishedErr
}

func (f *fakeAPI) AddJobComment(_ context.Context, _, _, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.comments = append(f.comments, body)
	return nil
}

func (f *fakeAPI) slept(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sleeps = append(f.sleeps, d)
}

func (f *fakeAPI) noted() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.comments...)
}

func (f *fakeAPI) CompleteJob(
	_ context.Context, _, id string, end runner.JobEnd,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.completed = append(f.completed, completion{
		jobID: id, succeeded: end.Succeeded, outcome: end.Outcome,
		session: end.SessionID, prURL: end.PRURL, limited: end.Limited,
		resetsAt: end.ResetsAt, blocked: end.Blocked, end: end,
	})
	f.completes <- struct{}{}
	return nil
}

func (f *fakeAPI) done() []completion {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]completion(nil), f.completed...)
}

type fakeSandbox struct {
	run   func(ctx context.Context, spec runner.SandboxSpec) (int, error)
	mu    sync.Mutex
	specs []runner.SandboxSpec
	// realSync runs the host's base-sync script for real instead of skipping it.
	// Either way it is not recorded in specs.
	realSync bool
}

func (f *fakeSandbox) Run(ctx context.Context, spec runner.SandboxSpec) (int, error) {
	if len(spec.Command) == 5 && spec.Command[3] == "sync" {
		if !f.realSync {
			// 4 is the script's "nothing to merge", so a fake without a real
			// checkout never looks like it merged the base.
			return 4, nil
		}
		cmd := exec.CommandContext(ctx, spec.Command[0], spec.Command[1:]...)
		cmd.Dir = spec.CloneDir
		if err := cmd.Run(); err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				return ee.ExitCode(), nil
			}
			return 1, err
		}
		return 0, nil
	}
	f.mu.Lock()
	f.specs = append(f.specs, spec)
	f.mu.Unlock()
	return f.run(ctx, spec)
}

// writes is a sandbox run that logs a session id and writes an outcome.
func writes(
	outcome string,
	exit int,
) func(context.Context, runner.SandboxSpec) (int, error) {
	return func(_ context.Context, spec runner.SandboxSpec) (int, error) {
		_, _ = io.WriteString(spec.Log, `{"type":"system","session_id":"sess-9"}`+"\n")
		commitFile(spec.CloneDir, "agent.txt", "work")
		if outcome != "" {
			_ = os.WriteFile(
				filepath.Join(spec.OutcomeDir, "outcome.md"),
				[]byte(outcome),
				0o644,
			)
		}
		return exit, nil
	}
}

// commitFile commits one file in dir, as the agent would. Errors are ignored: a
// test whose clone is broken on purpose still gets its outcome file.
func commitFile(dir, name, content string) {
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=a",
			"-c", "user.email=a@example.com"}, args...)...)
		cmd.Dir = dir
		_ = cmd.Run()
	}
	_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755)
	_ = os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644)
	run("add", "-A")
	run("commit", "-m", "work on "+name)
}

// testTimeLimitMinutes is an ordinary test job's claimed limit: with newEnv's
// Minute of a second it gives an attempt a 60s budget. A fake agent runs real
// git in the caller's goroutine, so on a loaded sandbox an attempt can outlast
// the 1s a scaled minute allows; the timeout tests set their own limit.
const testTimeLimitMinutes = 60

func newJob() *runner.ClaimedJob {
	return &runner.ClaimedJob{
		Routine: "", ChatID: "", LocalBranch: false, RequireReview: false,
		ID: jobID, TaskID: taskID, RepoID: repoID,
		RepoOwner: "xdoubleu", RepoName: "tools.xdoubleu.com",
		DefaultBranch: "main", Prompt: "# Task: Fix it",
		Branch: branch, TimeLimitMinutes: testTimeLimitMinutes,
		MCPClientID: "", MCPClientSecret: "", ResumeSessionID: "",
	}
}

type jobEnv struct {
	api     *fakeAPI
	sandbox *fakeSandbox
	runner  *runner.JobRunner
	dir     string
	remote  string
}

func newEnv(
	t *testing.T,
	sandbox func(context.Context, runner.SandboxSpec) (int, error),
	jobs ...*runner.ClaimedJob,
) *jobEnv {
	t.Helper()
	remote := newRemote(t)
	dir := t.TempDir()
	api := newFakeAPI(jobs...)
	sb := &fakeSandbox{run: sandbox, mu: sync.Mutex{}, specs: nil, realSync: false}
	return &jobEnv{
		api: api, sandbox: sb, dir: dir, remote: remote,
		runner: &runner.JobRunner{
			Alert: nil, OpenChat: nil, DiscardChat: nil, CommitChat: nil, ChatOrder: nil,
			API: api, Token: "frt_x", Paused: nil, MaxJobs: nil, Mode: nil,
			Allowed: func() ([]string, error) {
				return []string{"xdoubleu/tools.xdoubleu.com"}, nil
			},
			Git: &runner.Git{
				Dir: dir, RemoteURL: func(string, string) string { return remote }, Run: nil,
				RunWithEnv: nil,
			},
			Sandbox: sb, Harness: runner.ClaudeCode{Provider: ""}, HarnessFor: nil,
			ClaudeToken:   nil,
			OpenRouterKey: nil, PentestSecret: nil, AuthorEmail: "",
			MCP: nil, Credentials: nil, Proxy: nil, Sessions: nil, OnLimit: nil,
			Activity: nil, DataDir: dir,
			DiskFree: nil, Secrets: nil,
			GitHub: nil, ServerURL: "", LocalCI: false, PublishRetry: 0,
			CheckInEvery: 10 * time.Millisecond, Minute: time.Second, EventsEvery: 0,
			NoCIGrace: 0,
			// Waits are recorded, not slept, so a test never idles for an hour.
			Sleep: func(ctx context.Context, d time.Duration) {
				api.slept(d)
				select {
				case <-ctx.Done():
				case <-time.After(time.Millisecond):
				}
			},
			Now: nil, Preflight: nil, StopVMs: nil, SweepVMs: nil, Remount: nil,
			Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		},
	}
}

func TestAJobRunsInACloneOnItsBranchAndReportsItsOutcome(t *testing.T) {
	env := newEnv(t, writes("Did it.\nPR title: Fix it", 0), newJob())
	activity := runner.NewActivity(awakeStub())
	env.runner.Activity = activity

	ran, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.True(t, ran)

	require.Len(t, env.api.done(), 1)
	got := env.api.done()[0]
	assert.Equal(t, jobID, got.jobID)
	assert.True(t, got.succeeded)
	assert.Equal(t, "Did it.\nPR title: Fix it", got.outcome)
	assert.Equal(t, "sess-9", got.session)
	assert.True(t, activity.Idle(), "the job is over")

	require.Len(t, env.sandbox.specs, 1)
	spec := env.sandbox.specs[0]
	assert.Equal(t, filepath.Join(env.dir, "jobs", jobID, "clone"), spec.CloneDir)
	assert.Equal(t, jobID, spec.Env["FACTORY_JOB"])
	assert.Equal(t, jobID, spec.Env["WARDCASE_RUN"])
	assert.Equal(t, runner.SandboxOutcomePath, spec.Env["FACTORY_OUTCOME_PATH"])
	assert.Equal(t, repoID, spec.Env["FACTORY_REPO_ID"])
	assert.Equal(t, runner.ClaudeCode{Provider: ""}.Command(), spec.Command)
	assert.Contains(
		t,
		spec.Stdin,
		"Commit your work locally on the current branch ("+branch+")",
	)
	assert.True(
		t,
		strings.HasSuffix(spec.Stdin, "# Task: Fix it"),
		"the frozen prompt comes last",
	)

	// The clone is standalone, on the job branch, pointing at the real remote.
	assert.Equal(t, branch, gitIn(t, spec.CloneDir, "branch", "--show-current"))
	assert.Equal(t, env.remote, gitIn(t, spec.CloneDir, "remote", "get-url", "origin"))
	assert.FileExists(t, filepath.Join(spec.CloneDir, "README"))
	assert.NoDirExists(t, filepath.Join(spec.CloneDir, ".git", "worktrees"))
}

func TestACleanExitWithoutAnOutcomeFileIsAFailure(t *testing.T) {
	env := newEnv(t, writes("", 0), newJob())
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	got := env.api.done()[0]
	assert.False(t, got.succeeded, "nothing for the PR step to use")
	assert.Contains(t, got.outcome, "wrote no outcome file")
}

func TestTheRunnerRefusesWhatItsOwnRulesForbid(t *testing.T) {
	mutate := map[string]func(*runner.ClaimedJob){
		"a repo off the allowlist": func(j *runner.ClaimedJob) { j.RepoOwner = "evil" },
		"a branch outside agent/":  func(j *runner.ClaimedJob) { j.Branch = "main" },
		"an option as the branch": func(j *runner.ClaimedJob) {
			j.Branch = "--upload-pack=x"
		},
		"an option as the base":       func(j *runner.ClaimedJob) { j.DefaultBranch = "-x" },
		"a job id that names a path":  func(j *runner.ClaimedJob) { j.ID = "../../etc" },
		"a task id that names a path": func(j *runner.ClaimedJob) { j.TaskID = "../x" },
		"a session id that is an option": func(j *runner.ClaimedJob) {
			j.ResumeSessionID = "--dangerously-skip-permissions"
		},
	}
	for name, change := range mutate {
		job := newJob()
		change(job)
		env := newEnv(t, writes("x", 0), job)

		ran, err := env.runner.Next(context.Background())
		require.NoError(t, err, name)
		assert.True(t, ran, name)
		require.Len(t, env.api.done(), 1, name)
		assert.False(t, env.api.done()[0].succeeded, name)
		assert.Contains(t, env.api.done()[0].outcome, "Refused by the runner", name)
		assert.Empty(t, env.sandbox.specs, name+": nothing started")
		assert.NoDirExists(t, filepath.Join(env.dir, "jobs"), name+": nothing was cloned")
	}
}

func TestAnAllowlistThatCannotBeReadRefusesTheJob(t *testing.T) {
	env := newEnv(t, writes("x", 0), newJob())
	env.runner.Allowed = func() ([]string, error) {
		return nil, errors.New("config broken")
	}
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	got := env.api.done()[0]
	assert.False(t, got.succeeded)
	assert.Contains(t, got.outcome, "config broken")
	assert.Empty(t, env.sandbox.specs)
}

func TestFailuresAreReportedWithTheReasonAndWhatTheAgentWrote(t *testing.T) {
	for name, tc := range map[string]struct {
		run  func(context.Context, runner.SandboxSpec) (int, error)
		want string
	}{
		"a failing exit with no outcome": {writes("", 3), "exited with status 3"},
		"a sandbox that can't start": {
			func(context.Context, runner.SandboxSpec) (int, error) {
				return 0, errors.New("no vm")
			}, "could not run the job: no vm",
		},
	} {
		env := newEnv(t, tc.run, newJob())
		_, err := env.runner.Next(context.Background())
		require.NoError(t, err, name)
		got := env.api.done()[0]
		assert.False(t, got.succeeded, name)
		assert.Contains(t, got.outcome, tc.want, name)
	}

	// A non-zero exit with an outcome is the agent's outcome, kept as written.
	env := newEnv(t, writes("Half done.", 3), newJob())
	_, _ = env.runner.Next(context.Background())
	assert.True(t, env.api.done()[0].succeeded)
	assert.Contains(t, env.api.done()[0].outcome, "Half done.")
}

func TestAJobPastItsTimeLimitIsStopped(t *testing.T) {
	job := newJob()
	job.TimeLimitMinutes = 1
	env := newEnv(t, func(ctx context.Context, _ runner.SandboxSpec) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	}, job)
	start := time.Now()
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.Less(t, time.Since(start), 5*time.Second)
	got := env.api.done()[0]
	assert.False(t, got.succeeded)
	assert.Contains(t, got.outcome, "Timed out after 1 minutes")
}

func TestCheckInsCarryTheSessionAndAStopEndsTheJob(t *testing.T) {
	var env *jobEnv
	env = newEnv(t, func(ctx context.Context, spec runner.SandboxSpec) (int, error) {
		_, _ = io.WriteString(spec.Log, `{"session_id":"sess-1"}`+"\n")
		// The runner merges the base before the agent runs, so an early check-in
		// may land before the agent has a session; ask the server to stop only
		// once it does.
		env.api.mu.Lock()
		env.api.stop = true
		env.api.mu.Unlock()
		<-ctx.Done()
		return 0, ctx.Err()
	}, newJob())

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.False(t, got.succeeded)
	assert.Contains(t, got.outcome, "Stopped")
	assert.Equal(t, "sess-1", got.session)
	env.api.mu.Lock()
	defer env.api.mu.Unlock()
	assert.Contains(t, env.api.checkIns, "sess-1", "a check-in sent the session id")
}

func TestShuttingDownStillReportsTheJob(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	env := newEnv(t, func(c context.Context, _ runner.SandboxSpec) (int, error) {
		cancel()
		<-c.Done()
		return 0, c.Err()
	}, newJob())
	_, err := env.runner.Next(ctx)
	require.NoError(t, err)
	got := env.api.done()[0]
	assert.False(t, got.succeeded)
	assert.Contains(t, got.outcome, "shut down")
}

func TestACloneThatCannotBeMadeFailsTheJob(t *testing.T) {
	env := newEnv(t, writes("x", 0), newJob())
	env.runner.Git.RemoteURL = func(string, string) string {
		return filepath.Join(env.dir, "nope.git")
	}
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	got := env.api.done()[0]
	assert.False(t, got.succeeded)
	assert.Contains(t, got.outcome, "Could not prepare the clone")
	assert.Empty(t, env.sandbox.specs)
}

func TestTheMirrorIsUpdatedForTheNextJob(t *testing.T) {
	first := newJob()
	second := newJob()
	second.ID = "99999999-2222-3333-4444-555555555555"
	second.Branch = "agent/33333333-3333-4444-5555-666666666666-next"
	env := newEnv(t, writes("ok", 0), first, second)

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	// A commit lands upstream between the jobs.
	work := t.TempDir()
	gitIn(t, work, "clone", env.remote, "w")
	w := filepath.Join(work, "w")
	require.NoError(t, os.WriteFile(filepath.Join(w, "NEW"), []byte("x"), 0o644))
	gitIn(t, w, "add", ".")
	gitIn(t, w, "commit", "-m", "second")
	gitIn(t, w, "push", "origin", "main")

	_, err = env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(env.dir, "jobs", second.ID, "clone", "NEW"))
}

func TestACloneDoesNotShareObjectsWithTheMirror(t *testing.T) {
	env := newEnv(t, writes("ok", 0), newJob())
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	// A hostile write through the mount must not reach the mirror: no hard links,
	// and no alternates file pointing at it.
	clone := env.sandbox.specs[0].CloneDir
	assert.NoFileExists(t, filepath.Join(clone, ".git", "objects", "info", "alternates"))
	objects := gitIn(t, clone, "rev-parse", "HEAD")
	assert.NotEmpty(t, objects)
}

func TestLoopRunsJobsUntilItsContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	second := newJob()
	second.ID = "99999999-2222-3333-4444-555555555555"
	second.Branch = "agent/33333333-3333-4444-5555-666666666666-next"
	env := newEnv(t, writes("ok", 0), newJob(), second)

	go func() {
		for range 2 {
			<-env.api.completes
		}
		cancel()
	}()
	require.NoError(t, env.runner.LoopForTest(ctx,
		func(context.Context, time.Duration) {}, ticking()))
	assert.Len(t, env.api.done(), 2)
}

func TestLoopCleansStaleSessionsBeforeItClaims(t *testing.T) {
	env := newEnv(t, writes("ok", 0))
	root := sessionDirs(t, env, doneTask)
	env.api.finished = []string{doneTask}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.NoError(t, env.runner.LoopForTest(ctx,
		func(context.Context, time.Duration) {}, ticking()))
	assert.NoDirExists(t, filepath.Join(root, doneTask))
}

func TestLoopBacksOffOnErrorsAndEndsWhenRevoked(t *testing.T) {
	env := newEnv(t, writes("ok", 0))
	env.api.claimErr = errors.New("offline")
	ctx, cancel := context.WithCancel(context.Background())
	var slept []time.Duration
	calls := 0
	err := env.runner.LoopForTest(ctx, func(_ context.Context, d time.Duration) {
		slept = append(slept, d)
		calls++
		if calls == 3 {
			env.api.mu.Lock()
			env.api.claimErr = &runner.Error{Code: "unauthenticated", Message: "revoked"}
			env.api.mu.Unlock()
		}
	}, ticking())
	cancel()
	require.ErrorIs(t, err, runner.ErrRevoked)
	assert.Equal(t, []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}, slept)
}

func TestLoopStopsQuietlyWhenCancelledDuringAClaim(t *testing.T) {
	env := newEnv(t, writes("ok", 0))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.NoError(t, env.runner.LoopForTest(ctx,
		func(context.Context, time.Duration) {}, ticking()))

	ctx2, cancel2 := context.WithCancel(context.Background())
	env.api.claimErr = errors.New("context canceled")
	err := env.runner.LoopForTest(ctx2, func(context.Context, time.Duration) {
		cancel2()
	}, ticking())
	require.NoError(t, err)
}

func TestLoopWaitsOutAFastEmptyClaim(t *testing.T) {
	env := newEnv(t, writes("ok", 0))
	ctx, cancel := context.WithCancel(context.Background())
	var slept []time.Duration
	_ = env.runner.LoopForTest(ctx, func(_ context.Context, d time.Duration) {
		slept = append(slept, d)
		cancel()
	}, func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) })
	assert.Equal(
		t,
		[]time.Duration{time.Second},
		slept,
		"an instant empty answer isn't repeated at once",
	)
}

func TestTheOutcomeIsOnlyReadFromARegularFileUpToItsCap(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret")
	require.NoError(t, os.WriteFile(secret, []byte("host secret"), 0o600))

	for name, plant := range map[string]func(path string){
		"a symlink to a host file": func(p string) {
			require.NoError(t, os.Symlink(secret, p))
		},
		"a fifo": func(p string) { require.NoError(t, syscall.Mkfifo(p, 0o600)) },
	} {
		env := newEnv(t, func(_ context.Context, spec runner.SandboxSpec) (int, error) {
			plant(filepath.Join(spec.OutcomeDir, "outcome.md"))
			return 0, nil
		}, newJob())
		_, err := env.runner.Next(context.Background())
		require.NoError(t, err, name)
		got := env.api.done()[0]
		assert.False(t, got.succeeded, name)
		assert.NotContains(t, got.outcome, "host secret", name)
	}

	env := newEnv(t, writes(strings.Repeat("x", 50000), 0), newJob())
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.Len(t, env.api.done()[0].outcome, 9000, "capped")
}

func TestATimeoutNamesTheLimitThatApplied(t *testing.T) {
	hang := func(ctx context.Context, _ runner.SandboxSpec) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	}
	job := newJob()
	job.TimeLimitMinutes = 2
	env := newEnv(t, hang, job)
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.Contains(t, env.api.done()[0].outcome, "Timed out after 2 minutes")
}

func TestTheServerCannotStretchTheTimeLimit(t *testing.T) {
	job := newJob()
	job.TimeLimitMinutes = 1 << 40
	var deadline time.Time
	env := newEnv(t, func(ctx context.Context, _ runner.SandboxSpec) (int, error) {
		deadline, _ = ctx.Deadline()
		return 0, nil
	}, job)
	env.runner.Minute = time.Minute
	start := time.Now()
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.WithinDuration(t, start.Add(24*time.Hour), deadline, time.Minute)
}

func TestAJobClaimedAgainKeepsItsUnpushedCloneAndClearsTheRest(t *testing.T) {
	env := newEnv(t, writes("ok", 0), newJob(), newJob())
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	stale := filepath.Join(env.dir, "jobs", jobID, "clone", "STALE")
	require.NoError(t, os.WriteFile(stale, []byte("x"), 0o644))

	_, err = env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.True(
		t,
		env.api.done()[1].succeeded,
		"the second clone did not collide with the first",
	)
	assert.FileExists(t, stale, "work that was never pushed is not wiped")
	assert.NoDirExists(t, filepath.Join(env.dir, "jobs", ".kept-"+jobID))
}

func TestABrokenMirrorIsReplaced(t *testing.T) {
	env := newEnv(t, writes("ok", 0), newJob())
	// An interrupted first clone leaves a directory that is no repository.
	broken := filepath.Join(env.dir, "mirrors", "xdoubleu", "tools.xdoubleu.com.git")
	require.NoError(t, os.MkdirAll(broken, 0o755))

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.True(t, env.api.done()[0].succeeded)
}

func TestAJobWithoutARepoLimitGetsTheDefault(t *testing.T) {
	job := newJob()
	job.TimeLimitMinutes = 0
	var deadline time.Time
	env := newEnv(t, func(ctx context.Context, _ runner.SandboxSpec) (int, error) {
		deadline, _ = ctx.Deadline()
		return 0, nil
	}, job)
	env.runner.Minute = time.Minute
	start := time.Now()
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.WithinDuration(t, start.Add(runner.DefaultTimeLimit), deadline, time.Minute)
}

const replyJobID = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"

// replyJob is the job a Reply queues after newJob's: same task and branch, the
// first job's session to resume.
func replyJob() *runner.ClaimedJob {
	job := newJob()
	job.ID = replyJobID
	job.Prompt = "CI is red, fix it"
	job.ResumeSessionID = "sess-9"
	return job
}

// ranFirstJob runs newJob to the end and pushes its branch, as the publish step
// would have, so a Reply has something to restore.
func ranFirstJob(t *testing.T, env *jobEnv) {
	t.Helper()
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	clone := env.sandbox.specs[0].CloneDir
	gitIn(t, clone, "push", "origin", branch)
}

func TestEveryJobGetsItsTasksSessionDirectory(t *testing.T) {
	env := newEnv(t, writes("ok", 0), newJob())
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	spec := env.sandbox.specs[0]
	assert.Equal(t, filepath.Join(env.dir, "sessions", taskID), spec.SessionDir)
	assert.DirExists(t, spec.SessionDir)
	assert.Equal(t, runner.SandboxSessionDir, spec.Env["CLAUDE_CONFIG_DIR"])
	assert.Equal(
		t,
		runner.ClaudeCode{Provider: ""}.Command(),
		spec.Command,
		"a first job starts fresh",
	)
}

func TestAReplyResumesTheSessionOnTheTasksBranch(t *testing.T) {
	var runs int
	env := newEnv(t, func(
		ctx context.Context, spec runner.SandboxSpec,
	) (int, error) {
		runs++
		if runs == 1 {
			return writes("First.", 0)(ctx, spec)
		}
		commitFile(spec.CloneDir, "fix.txt", "fixed")
		_ = os.WriteFile(
			filepath.Join(spec.OutcomeDir, "outcome.md"),
			[]byte("Fixed."),
			0o644,
		)
		return 0, nil
	}, newJob())
	ranFirstJob(t, env)
	env.api.jobs = append(env.api.jobs, replyJob())

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	first, second := env.sandbox.specs[0], env.sandbox.specs[1]
	assert.Equal(t, first.SessionDir, second.SessionDir, "the same task, the same session")
	assert.Equal(t, runner.ClaudeCode{Provider: ""}.Resume("sess-9"), second.Command)
	assert.Contains(t, second.Command, "--resume")
	assert.True(t, strings.HasSuffix(second.Stdin, "CI is red, fix it"))
	assert.Equal(t, branch, gitIn(t, second.CloneDir, "branch", "--show-current"))
	assert.FileExists(t, filepath.Join(second.CloneDir, "agent.txt"), "the earlier work")
	assert.Equal(t, env.remote, gitIn(t, second.CloneDir, "remote", "get-url", "origin"))

	got := env.api.done()[1]
	assert.Equal(t, replyJobID, got.jobID)
	assert.True(t, got.succeeded, got.outcome)
	assert.Equal(t, "Fixed.", got.outcome)
}

func TestAResumeThatAddsNoCommitPublishesTheBranchsEarlierWork(t *testing.T) {
	var runs int
	env := newEnv(t, func(
		ctx context.Context, spec runner.SandboxSpec,
	) (int, error) {
		runs++
		if runs == 1 {
			return writes("First.", 0)(ctx, spec)
		}
		_ = os.WriteFile(
			filepath.Join(spec.OutcomeDir, "outcome.md"),
			[]byte("Nothing."),
			0o644,
		)
		return 0, nil
	}, newJob())
	ranFirstJob(t, env)
	env.api.jobs = append(env.api.jobs, replyJob())

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	got := env.api.done()[1]
	assert.True(t, got.succeeded, got.outcome)
}

func TestAResumeThatAddsNoCommitToABranchWithoutWorkIsNotPublishable(t *testing.T) {
	var runs int
	env := newEnv(t, func(
		_ context.Context, spec runner.SandboxSpec,
	) (int, error) {
		runs++
		if runs == 1 {
			gitIn(t, spec.CloneDir, "-c", "user.name=a", "-c", "user.email=a@x.io",
				"commit", "-q", "--allow-empty", "-m", "nothing")
		}
		_ = os.WriteFile(
			filepath.Join(spec.OutcomeDir, "outcome.md"),
			[]byte("Nothing."),
			0o644,
		)
		return 0, nil
	}, newJob())
	ranFirstJob(t, env)
	env.api.jobs = append(env.api.jobs, replyJob())

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	got := env.api.done()[1]
	assert.False(t, got.succeeded)
	assert.Contains(t, got.outcome, "change nothing")
}

func TestAReplyThatRewritesTheBranchIsRefused(t *testing.T) {
	var runs int
	env := newEnv(t, func(
		ctx context.Context, spec runner.SandboxSpec,
	) (int, error) {
		runs++
		if runs == 1 {
			return writes("First.", 0)(ctx, spec)
		}
		gitIn(t, spec.CloneDir, "reset", "--hard", "HEAD~1")
		commitFile(spec.CloneDir, "other.txt", "x")
		_ = os.WriteFile(
			filepath.Join(spec.OutcomeDir, "outcome.md"),
			[]byte("Redone."),
			0o644,
		)
		return 0, nil
	}, newJob())
	ranFirstJob(t, env)
	env.api.jobs = append(env.api.jobs, replyJob())

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	got := env.api.done()[1]
	assert.False(t, got.succeeded)
	assert.Contains(t, got.outcome, "no longer builds on where the job began")
}

func openCodeJob() *runner.ClaimedJob {
	job := newJob()
	return job
}

// writesOpenCode is a sandbox run that logs an OpenCode-shaped event with a session
// id and writes an outcome, as `opencode run --format json` would.
func writesOpenCode(
	outcome string,
) func(context.Context, runner.SandboxSpec) (int, error) {
	return func(_ context.Context, spec runner.SandboxSpec) (int, error) {
		_, _ = io.WriteString(spec.Log,
			`{"type":"step_start","sessionID":"ses_42","part":{}}`+"\n")
		commitFile(spec.CloneDir, "agent.txt", "work")
		_ = os.WriteFile(filepath.Join(spec.OutcomeDir, "outcome.md"), []byte(outcome), 0o644)
		return 0, nil
	}
}

func TestAnOpenCodeJobRunsTheOpenCodeCommandAndReportsItsSession(t *testing.T) {
	env := newEnv(t, writesOpenCode("Did it."), openCodeJob())
	env.runner.Harness = runner.OpenCode{Model: "vendor/model", Provider: ""}
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	spec := env.sandbox.specs[0]
	assert.Equal(t, runner.OpenCode{Model: "vendor/model", Provider: ""}.Command(),
		spec.Command)
	assert.Equal(t, runner.SandboxSessionDir, spec.Env["XDG_DATA_HOME"])
	assert.NotContains(t, spec.Env, "CLAUDE_CONFIG_DIR")
	assert.Equal(t, runner.SandboxOutcomePath, spec.Env["FACTORY_OUTCOME_PATH"])

	got := env.api.done()[0]
	assert.True(t, got.succeeded, got.outcome)
	assert.Equal(t, "ses_42", got.session, "the OpenCode session id is what gets reported")
}

func TestAnOpenCodeModePicksTheHarnessAtEachClaim(t *testing.T) {
	env := newEnv(t, writesOpenCode("Did it."), openCodeJob())
	env.runner.Mode = func() string { return runner.ModeOpenCode }
	env.runner.HarnessFor = func() runner.Harness {
		return runner.OpenCode{Model: "vendor/model", Provider: ""}
	}
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	assert.Equal(t, runner.HarnessOpenCode, env.api.claimedHarness)
	assert.Equal(t, "vendor/model", env.api.claimedModel)
	assert.Equal(t, runner.OpenCode{Model: "vendor/model", Provider: ""}.Command(),
		env.sandbox.specs[0].Command)
}

func TestAnOpenCodeModeWithoutAModelClaimsNothing(t *testing.T) {
	env := newEnv(t, writesOpenCode("Did it."), openCodeJob())
	env.runner.Mode = func() string { return runner.ModeOpenCode }
	env.runner.HarnessFor = func() runner.Harness {
		return runner.OpenCode{Model: "", Provider: ""}
	}
	_, err := env.runner.Next(context.Background())
	require.ErrorContains(t, err, "fallback-model")
	assert.Empty(t, env.api.claimedHarness)
}

func TestAnOpenCodeReplyResumesItsSession(t *testing.T) {
	var runs int
	env := newEnv(t, func(
		ctx context.Context, spec runner.SandboxSpec,
	) (int, error) {
		runs++
		if runs == 1 {
			return writesOpenCode("First.")(ctx, spec)
		}
		commitFile(spec.CloneDir, "fix.txt", "fixed")
		_ = os.WriteFile(
			filepath.Join(spec.OutcomeDir, "outcome.md"),
			[]byte("Fixed."),
			0o644,
		)
		return 0, nil
	}, openCodeJob())
	env.runner.Harness = runner.OpenCode{Model: "vendor/model", Provider: ""}
	ranFirstJob(t, env)

	reply := replyJob()
	reply.ResumeSessionID = "ses_42"
	env.api.jobs = append(env.api.jobs, reply)
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	second := env.sandbox.specs[1]
	assert.Equal(
		t,
		runner.OpenCode{Model: "vendor/model", Provider: ""}.Resume("ses_42"),
		second.Command,
	)
	assert.Equal(t, env.sandbox.specs[0].SessionDir, second.SessionDir)
	assert.True(t, env.api.done()[1].succeeded, env.api.done()[1].outcome)
}

func TestAClaudeCodeJobStillRunsClaudeCode(t *testing.T) {
	env := newEnv(t, writes("ok", 0), newJob())
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.Equal(t, runner.ClaudeCode{Provider: ""}.Command(),
		env.sandbox.specs[0].Command)
	assert.Contains(t, env.sandbox.specs[0].Env, "CLAUDE_CONFIG_DIR")
}

func TestLoopClaimsNothingWhileStopped(t *testing.T) {
	env := newEnv(t, writes("ok", 0), newJob())
	ctx, cancel := context.WithCancel(context.Background())
	stopped := true
	env.runner.Paused = func() bool { return stopped }

	sleeps := 0
	require.NoError(t, env.runner.LoopForTest(ctx,
		func(context.Context, time.Duration) {
			if sleeps++; sleeps == 3 {
				stopped = false
				go func() {
					<-env.api.completes
					cancel()
				}()
			}
		}, ticking()))
	assert.Equal(t, 3, sleeps, "claimed only after the start")
	assert.Len(t, env.api.done(), 1)
}

func TestTheMacsModeDecidesTheHarnessNotTheJob(t *testing.T) {
	job := openCodeJob()
	env := newEnv(t, writes("ok", 0), job)
	env.runner.Mode = func() string { return runner.ModeClaude }

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.Equal(t, runner.ClaudeCode{Provider: ""}.Command(),
		env.sandbox.specs[0].Command)
	assert.True(t, env.api.done()[0].succeeded, env.api.done()[0].outcome)
}

func TestModeOffRefusesEveryJob(t *testing.T) {
	env := newEnv(t, writes("ok", 0), newJob())
	env.runner.Mode = func() string { return runner.ModeOff }

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.Empty(t, env.sandbox.specs)
	assert.False(t, env.api.done()[0].succeeded)
	assert.Contains(t, env.api.done()[0].outcome, "mode is off")
}

func TestAReplyOfAnotherHarnessContinuesOnItsBranch(t *testing.T) {
	var runs int
	env := newEnv(t, func(
		ctx context.Context, spec runner.SandboxSpec,
	) (int, error) {
		runs++
		if runs == 1 {
			return writes("First.", 0)(ctx, spec)
		}
		commitFile(spec.CloneDir, "fix.txt", "fixed")
		_ = os.WriteFile(
			filepath.Join(spec.OutcomeDir, "outcome.md"),
			[]byte("Fixed."),
			0o644,
		)
		return 0, nil
	}, newJob())
	env.runner.Mode = func() string { return runner.ModeClaude }
	ranFirstJob(t, env)

	reply := replyJob()
	reply.ResumeSessionID = "ses_42" // the session was started on OpenCode
	env.api.jobs = append(env.api.jobs, reply)
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	second := env.sandbox.specs[1]
	assert.Equal(t, runner.ClaudeCode{Provider: ""}.Command(), second.Command,
		"the other harness's session is not resumed")
	assert.Contains(t, second.Stdin, "continuing earlier work")
	assert.FileExists(t, filepath.Join(second.CloneDir, "agent.txt"), "the earlier work")
	got := env.api.done()[1]
	assert.True(t, got.succeeded, got.outcome)
}

func TestARerunTaskWithAPushedBranchContinuesFromIt(t *testing.T) {
	var runs int
	env := newEnv(t, func(
		ctx context.Context, spec runner.SandboxSpec,
	) (int, error) {
		runs++
		if runs == 1 {
			return writes("First.", 0)(ctx, spec)
		}
		commitFile(spec.CloneDir, "more.txt", "more")
		_ = os.WriteFile(
			filepath.Join(spec.OutcomeDir, "outcome.md"), []byte("More."), 0o644,
		)
		return 0, nil
	}, newJob())
	ranFirstJob(t, env)
	rerun := replyJob()
	rerun.ResumeSessionID = ""
	env.api.jobs = append(env.api.jobs, rerun)

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	second := env.sandbox.specs[1]
	assert.Equal(t, runner.ClaudeCode{Provider: ""}.Command(),
		second.Command, "no session to resume")
	assert.Contains(t, second.Stdin, "continuing earlier work")
	assert.Contains(t, second.Stdin, "Merge origin/main")
	assert.FileExists(t, filepath.Join(second.CloneDir, "agent.txt"), "the earlier work")
	got := env.api.done()[1]
	assert.True(t, got.succeeded, got.outcome)
}
