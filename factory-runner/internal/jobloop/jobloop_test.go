package jobloop_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

const passAll = "\n\nChecks: lint=pass, test=pass, docs=pass"

// attempts is a sandbox that answers each run with the next script, the last one
// repeating. A script gets the 1-based attempt number and the run's spec.
func attempts(
	scripts ...func(n int, spec jobloop.SandboxSpec) int,
) func(context.Context, jobloop.SandboxSpec) (int, error) {
	n := 0
	return func(_ context.Context, spec jobloop.SandboxSpec) (int, error) {
		n++
		return scripts[min(n, len(scripts))-1](n, spec), nil
	}
}

// agentRuns logs a session, optionally commits a file named after the attempt (a
// real new commit) and writes the outcome.
func agentRuns(outcome string, commit bool) func(int, jobloop.SandboxSpec) int {
	return func(n int, spec jobloop.SandboxSpec) int {
		_, _ = fmt.Fprintln(spec.Log, `{"type":"system","session_id":"sess-9"}`)
		if commit {
			commitFile(spec.CloneDir, fmt.Sprintf("agent-%d.txt", n), "work")
		}
		if outcome != "" {
			_ = os.WriteFile(filepath.Join(spec.OutcomeDir, "outcome.md"),
				[]byte(outcome), 0o644)
		}
		return 0
	}
}

func cloneHead(t *testing.T, p *publishing) func() string {
	t.Helper()
	return func() string {
		return gitIn(t, p.sandbox.specs[0].CloneDir, "rev-parse", "HEAD")
	}
}

func ciRed(names ...string) jobloop.PullStatus {
	st := jobloop.PullStatus{
		State: jobloop.PullOpen, HeadSHA: "", CI: jobloop.CIFailure, Failed: nil,
		Conflict: false, NoChecks: false,
	}
	for _, n := range names {
		st.Failed = append(st.Failed, jobloop.CheckFailure{Name: n, Excerpt: n + " broke"})
	}
	return st
}

func TestAFailedGateIsRetriedInTheSameSessionUntilThePullRequestMerges(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(
		agentRuns("First try\n\nChecks: lint=pass, test=fail", true),
		agentRuns("Second try"+passAll, true),
	))

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, p.sandbox.specs, 3)
	second := p.sandbox.specs[1]
	assert.Equal(t, jobloop.ClaudeCode{Provider: ""}.Resume("sess-9"), second.Command)
	assert.Contains(t, second.Stdin, "test fail")
	assert.NotContains(t, second.Stdin, "Commit your work locally", "no preamble again")

	got := p.api.done()
	require.Len(t, got, 1, "one job, one completion")
	assert.True(t, got[0].succeeded)
	assert.NotEmpty(t, got[0].prURL)
	assert.Equal(t, "Second try"+passAll, got[0].outcome)
	assert.Equal(t, map[string]int{"gate": 1}, jobloop.RetriesOf(got[0].end))

	assert.Equal(t, []string{
		"Attempt 2: not published: not every check passed (test fail), retrying",
	}, p.api.noted())
	assert.Contains(t, strings.Join(p.api.logged(), "\n"), `"type":"runner"`)
	assert.Len(t, p.gh.opened, 1, "only the attempt that passes is opened")
}

func TestRedCIAfterThePullRequestOpensIsFedBackAndPushedAgain(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(
		agentRuns("Did it"+passAll, true),
		agentRuns("Fixed CI"+passAll, true),
	))
	p.gh.head = cloneHead(t, p)
	p.gh.statuses = []jobloop.PullStatus{
		ciRed("api-test", "web-lint"),
		{State: jobloop.PullOpen, HeadSHA: "", CI: jobloop.CIPending,
			Failed: nil, Conflict: false, NoChecks: false},
	}

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, p.sandbox.specs, 3)
	feedback := p.sandbox.specs[1].Stdin
	assert.Contains(t, feedback, "CI failed on api-test, web-lint")
	assert.Contains(t, feedback, "api-test broke")
	assert.Contains(t, feedback, "https://github.com/xdoubleu/tools.xdoubleu.com/pull/7")
	assert.Equal(t, []string{"Attempt 2: CI failed on api-test, web-lint, retrying"},
		p.api.noted())

	got := p.api.done()[0]
	assert.True(t, got.succeeded)
	assert.Equal(t, map[string]int{"ci": 1}, jobloop.RetriesOf(got.end))
	assert.Equal(t, "Fixed CI"+passAll, got.outcome)
	assert.NotEmpty(t, p.remoteBranch(t))
}

func TestACIFailureOnAnOlderCommitIsIgnored(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(agentRuns("Did it"+passAll, true)))
	stale := ciRed("api-test")
	stale.HeadSHA = "0000000000000000000000000000000000000000"
	p.gh.statuses = []jobloop.PullStatus{
		stale, {State: jobloop.PullMerged, HeadSHA: "", CI: "",
			Failed: nil, Conflict: false, NoChecks: false},
	}
	p.gh.head = cloneHead(t, p)

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)
	assert.Len(t, p.sandbox.specs, 1, "a red check of a replaced commit is no retry")
	assert.True(t, p.api.done()[0].succeeded)
}

func TestTheSameFailureTwiceWithNoNewCommitStopsTheLoop(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(
		agentRuns("Did it"+passAll, true),
		agentRuns("Tried"+passAll, false),
	))
	p.gh.head = cloneHead(t, p)
	p.gh.statuses = []jobloop.PullStatus{ciRed("api-test")}

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	assert.Len(t, p.sandbox.specs, 3)
	got := p.api.done()[0]
	assert.False(t, got.succeeded)
	assert.Contains(t, got.outcome, "Stopped: no progress")
	assert.Contains(t, got.outcome, "CI failed on api-test")
	assert.NotEmpty(t, got.prURL, "the open pull request stays linked")
}

func TestARepeatedGateFailureWithNoNewCommitStopsTheLoop(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(
		agentRuns("Did it\n\nChecks: lint=pass, test=fail", true),
		agentRuns("Again\n\nChecks: lint=pass, test=fail", false),
	))

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	assert.Len(t, p.sandbox.specs, 3)
	got := p.api.done()[0]
	assert.Contains(t, got.outcome, "Stopped: no progress")
	assert.Empty(t, got.prURL)
	assert.Empty(t, p.gh.opened)
}

func TestADifferentFailureIsNotNoProgress(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(
		agentRuns("One\n\nChecks: lint=fail, test=pass", true),
		agentRuns("Two\n\nChecks: lint=pass, test=fail", true),
		agentRuns("Three"+passAll, true),
	))

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	assert.Len(t, p.sandbox.specs, 4)
	assert.True(t, p.api.done()[0].succeeded)
	assert.NotEmpty(t, p.api.done()[0].prURL)
}

func TestABlockedLineStopsTheLoopAtOnce(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(agentRuns(
		"Could not run it\n\nChecks: lint=pass, test=fail\nBlocked: no module cache", true)))

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	assert.Len(t, p.sandbox.specs, 1)
	got := p.api.done()[0]
	assert.Equal(t, "no module cache", got.blocked)
	assert.Empty(t, p.api.noted())
}

func TestABlockedJobWhosePullRequestOpenedStillGetsItsRedCI(t *testing.T) {
	t.Parallel()
	blocked := "Did it\n\nBlocked: no node_modules\nChecks: lint=pass, " +
		"test=not run (CI checks it), docs=pass"
	p := newPublishing(t, attempts(
		agentRuns(blocked, true),
		agentRuns("Fixed CI"+passAll, true),
	))
	p.gh.head = cloneHead(t, p)
	p.gh.statuses = []jobloop.PullStatus{
		ciRed("web-test"),
		{State: jobloop.PullMerged, HeadSHA: "", CI: "",
			Failed: nil, Conflict: false, NoChecks: false},
	}

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, p.sandbox.specs, 3)
	assert.Contains(t, p.sandbox.specs[1].Stdin, "CI failed on web-test")
	assert.True(t, p.api.done()[0].succeeded)
}

func TestAPullRequestClosedWithoutMergingEndsTheJob(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(agentRuns("Did it"+passAll, true)))
	p.gh.statuses = []jobloop.PullStatus{{
		State: jobloop.PullClosed, HeadSHA: "", CI: "", Failed: nil,
		Conflict: false, NoChecks: false,
	}}

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	got := p.api.done()[0]
	assert.False(t, got.succeeded)
	assert.Contains(t, got.outcome, "closed without merging")
	assert.NotEmpty(t, got.prURL)
}

func TestARunnerShutdownWhileParkingEndsTheJobAndTellsTheServer(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := newPublishing(t, attempts(agentRuns("Did it"+passAll, true)))
	p.gh.statuses = []jobloop.PullStatus{{
		State: jobloop.PullOpen, HeadSHA: "", CI: jobloop.CIPending, Failed: nil,
		Conflict: false, NoChecks: false,
	}}
	p.gh.onRead = cancel

	_, err := p.runner.Next(ctx)
	require.NoError(t, err)
	assert.Contains(t, p.api.done()[0].outcome, "The runner shut down")
}

func TestAFailedReadOfThePullRequestStillParks(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(agentRuns("Did it"+passAll, true)))
	p.gh.statusErrs = 3

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	got := p.api.done()[0]
	assert.True(t, got.succeeded, "the work is fine; the board reads the PR next")
	assert.NotEmpty(t, got.prURL)
	assert.Equal(t, 1, p.gh.reads)
}

func TestAGateOnlyCIChecksStillOpensThePullRequest(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(agentRuns(
		"Platform fix\n\nChecks: lint=pass, build-mac=not run (CI checks it)", true)))

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	assert.Len(t, p.sandbox.specs, 1)
	assert.NotEmpty(t, p.api.done()[0].prURL)
}

func TestAUsageLimitEndsTheJobLimitedWithItsSessionForTheServerToRequeue(t *testing.T) {
	t.Parallel()
	reset := time.Now().Add(2 * time.Hour)
	p := newPublishing(t, attempts(
		func(_ int, spec jobloop.SandboxSpec) int {
			_, _ = fmt.Fprintln(spec.Log, `{"type":"system","session_id":"sess-9"}`)
			_, _ = fmt.Fprintln(spec.Log, rejectedAt(reset.Unix()))
			return 1
		},
		agentRuns("Done"+passAll, true),
	))

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	assert.Len(t, p.sandbox.specs, 1, "the VM is not kept through the wait")
	got := p.api.done()[0]
	assert.True(t, got.limited)
	assert.False(t, got.succeeded)
	assert.Equal(t, "sess-9", got.session)
	assert.Equal(t, time.Unix(reset.Unix(), 0).UTC(), got.resetsAt)
}

func TestAJobWithoutAPublisherStillEndsAfterOneAttempt(t *testing.T) {
	t.Parallel()
	env := newEnv(t, attempts(agentRuns("Did it\n\nChecks: test=fail", true)), newJob())
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.Len(t, env.sandbox.specs, 1, "nothing to publish to, nothing to retry")
	assert.True(t, env.api.done()[0].succeeded)
}

func TestTheAttemptLimitEndsALoopThatNeverGetsAnywhere(t *testing.T) {
	t.Parallel()
	n := 0
	p := newPublishing(t, func(_ context.Context, spec jobloop.SandboxSpec) (int, error) {
		n++
		// A new commit each time, a different failure each time.
		return agentRuns(fmt.Sprintf("Try\n\nChecks: gate%d=fail", n), true)(n, spec), nil
	})

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	assert.Len(t, p.sandbox.specs, 21)
	assert.Contains(t, p.api.done()[0].outcome, "Stopped after 20 attempts")
}

func TestARetryNeedsASessionToResume(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, func(_ context.Context, spec jobloop.SandboxSpec) (int, error) {
		commitFile(spec.CloneDir, "a.txt", "x")
		_ = os.WriteFile(filepath.Join(spec.OutcomeDir, "outcome.md"),
			[]byte("Try\n\nChecks: test=fail"), 0o644)
		return 0, nil
	})

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)
	assert.Len(t, p.sandbox.specs, 1)
	assert.Contains(t, p.api.done()[0].outcome, "no session to resume")
}

func TestTheVMIsKeptForTheWholeJobWhenTheSandboxCanKeepIt(t *testing.T) {
	t.Parallel()
	exec := newExecScript(routesAnswer)
	box := sandboxWith(t, exec)

	session, err := box.Open(context.Background(), spec(t, &bytes.Buffer{}))
	require.NoError(t, err)
	for _, in := range []string{"first", "again"} {
		code, execErr := session.Exec(context.Background(), []string{"claude"}, in,
			&bytes.Buffer{})
		require.NoError(t, execErr)
		assert.Zero(t, code)
	}
	killsBefore := countOf(exec.steps(), "kill")
	session.Close()

	steps := exec.steps()
	assert.Equal(t, 1, countOf(steps, "run"), "one VM")
	assert.Equal(t, 2, countOf(steps, "exec"))
	assert.Equal(t, killsBefore+1, countOf(steps, "kill"), "destroyed on Close")

	execs := exec.find("exec")
	assert.Contains(t, strings.Join(execs[0], " "), "npm ci", "setup runs first")
	assert.NotContains(t, strings.Join(execs[1], " "), "npm ci", "and once")
}

func TestAnUnreadableBranchTipDoesNotStopAPublishedJob(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(agentRuns("Did it"+passAll, true)))
	p.runner.Git.Run = func(
		ctx context.Context, dir string, args ...string,
	) ([]byte, error) {
		if len(args) > 0 && args[0] == "rev-parse" && args[1] != "--verify" {
			return nil, errors.New("no")
		}
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		return cmd.CombinedOutput()
	}

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)
	assert.NotEmpty(t, p.api.done()[0].prURL)
}

func countOf(steps []string, name string) int {
	n := 0
	for _, s := range steps {
		if s == name {
			n++
		}
	}
	return n
}

func TestANonZeroExitWithACompleteOutcomeIsPublishedAndArmed(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, writes("Fix the redirect"+passAll, 1))

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	got := p.api.done()[0]
	assert.True(t, got.succeeded,
		"the exit code alone does not fail the job: "+got.outcome)
	assert.NotEmpty(t, got.prURL)
	assert.Equal(t, "Fix the redirect"+passAll, got.outcome,
		"the agent's own outcome is what the pull request carries")
	require.Len(t, p.gh.opened, 1)
	assert.False(t, p.gh.opened[0].NoAutoMerge, "CI is the gate, as for any attempt")
}

func TestTheRunParksWhileChecksArePending(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(agentRuns("Did it"+passAll, true)))
	p.gh.head = cloneHead(t, p)
	p.gh.statuses = []jobloop.PullStatus{{
		State: jobloop.PullOpen, HeadSHA: "", CI: jobloop.CIPending,
		Failed: nil, Conflict: false, NoChecks: false,
	}}

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	got := p.api.done()[0]
	assert.True(t, got.succeeded)
	assert.NotEmpty(t, got.prURL, "the board follows the pull request from here")
	assert.Equal(t, 1, p.gh.reads, "one read, no polling")
	assert.Empty(t, p.api.sleeps, "pending checks do not hold the VM")
}

func TestAConflictingPullRequestIsHandedBackWithTheBaseFetched(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(
		agentRuns("Did it"+passAll, true),
		agentRuns("Merged main"+passAll, true),
	))
	p.gh.head = cloneHead(t, p)
	p.gh.statuses = []jobloop.PullStatus{
		{State: jobloop.PullOpen, HeadSHA: "", CI: jobloop.CISuccess, Failed: nil,
			Conflict: true, NoChecks: false},
		{State: jobloop.PullOpen, HeadSHA: "", CI: jobloop.CIPending, Failed: nil,
			Conflict: false, NoChecks: false},
	}

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, p.sandbox.specs, 3)
	feedback := p.sandbox.specs[1].Stdin
	assert.Contains(t, feedback, "conflicts with main")
	assert.Contains(t, feedback, "merge, not a rebase")
	got := p.api.done()[0]
	assert.True(t, got.succeeded)
	assert.Equal(t, "Merged main"+passAll, got.outcome,
		"the resumed run repairs the conflict, then parks")
	assert.Equal(t, map[string]int{"conflict": 1}, jobloop.RetriesOf(got.end))
}

func bareStatus() jobloop.PullStatus {
	return jobloop.PullStatus{
		State: jobloop.PullOpen, HeadSHA: "", CI: jobloop.CIPending, Failed: nil,
		Conflict: false, NoChecks: true,
	}
}

func TestNoChecksAfterTheGracePark(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(agentRuns("Did it"+passAll, true)))
	// A fake clock that only the recorded sleeps advance, so the grace cannot race
	// the first status read on a slow machine.
	now := time.Now()
	p.runner.Now = func() time.Time { return now }
	p.runner.Sleep = func(_ context.Context, d time.Duration) {
		now = now.Add(d)
		p.api.slept(d)
	}
	p.runner.NoCIGrace = 20 * time.Millisecond
	p.gh.head = cloneHead(t, p)
	p.gh.statuses = []jobloop.PullStatus{bareStatus()}

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	got := p.api.done()
	require.Len(t, got, 1)
	assert.True(t, got[0].succeeded)
	assert.NotEmpty(t, got[0].prURL)
	assert.Equal(t, "Did it"+passAll, got[0].outcome)
	assert.GreaterOrEqual(t, p.gh.reads, 2, "the grace is waited out before parking")
	assert.NotEmpty(t, p.api.sleeps, "the no-CI grace is kept")
}

func TestChecksAppearingWithinTheGraceStillPark(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(agentRuns("Did it"+passAll, true)))
	p.runner.NoCIGrace = time.Hour
	p.gh.head = cloneHead(t, p)
	p.gh.statuses = []jobloop.PullStatus{
		bareStatus(), bareStatus(),
		{State: jobloop.PullOpen, HeadSHA: "", CI: jobloop.CIPending, Failed: nil,
			Conflict: false, NoChecks: false},
		{State: jobloop.PullMerged, HeadSHA: "", CI: "", Failed: nil,
			Conflict: false, NoChecks: false},
	}

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	got := p.api.done()[0]
	assert.True(t, got.succeeded)
	assert.Equal(t, "Did it"+passAll, got.outcome)
}

// agentEmptyCommit commits nothing but an empty commit, then writes the outcome.
func agentEmptyCommit(outcome string) func(int, jobloop.SandboxSpec) int {
	return func(_ int, spec jobloop.SandboxSpec) int {
		cmd := exec.Command("git", "-c", "user.name=a", "-c", "user.email=a@example.com",
			"commit", "--allow-empty", "-m", "empty")
		cmd.Dir = spec.CloneDir
		_ = cmd.Run()
		return agentRuns(outcome, false)(1, spec)
	}
}

func TestAnEmptyDiffAfterTheBranchMergedEndsTheJobWithThatPullRequest(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(agentEmptyCommit("Nothing left"+passAll)))
	p.gh.merged = "https://github.com/xdoubleu/tools.xdoubleu.com/pull/3777"

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, p.sandbox.specs, 1, "no retry")
	done := p.api.done()
	require.Len(t, done, 1)
	assert.True(t, done[0].succeeded)
	assert.Equal(t, p.gh.merged, done[0].prURL)
}

func TestAnEmptyDiffWithoutAMergedPullRequestIsStillRetried(t *testing.T) {
	t.Parallel()
	for name, err := range map[string]error{
		"none merged": nil, "lookup failed": errors.New("status 502"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPublishing(t, attempts(
				agentEmptyCommit("Nothing"+passAll),
				agentRuns("Something"+passAll, true),
			))
			p.gh.mergedErr = err

			_, nextErr := p.runner.Next(context.Background())
			require.NoError(t, nextErr)

			assert.Greater(t, len(p.sandbox.specs), 1)
		})
	}
}
