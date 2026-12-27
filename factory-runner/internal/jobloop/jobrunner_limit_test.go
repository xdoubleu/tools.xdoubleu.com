package jobloop_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

// limitSandbox emits stream lines, optionally commits work and writes an outcome, and
// exits with the given status.
func limitSandbox(
	lines []string,
	outcome string,
	exit int,
) func(context.Context, jobloop.SandboxSpec) (int, error) {
	return func(_ context.Context, spec jobloop.SandboxSpec) (int, error) {
		for _, l := range lines {
			_, _ = io.WriteString(spec.Log, l+"\n")
		}
		if outcome != "" {
			commitFile(spec.CloneDir, "agent.txt", "work")
			_ = os.WriteFile(filepath.Join(spec.OutcomeDir, "outcome.md"),
				[]byte(outcome), 0o644)
		}
		return exit, nil
	}
}

func rejectedAt(secs int64) string {
	return fmt.Sprintf(`{"type":"rate_limit_event","rate_limit_info":`+
		`{"status":"rejected","resetsAt":%d,"rateLimitType":"five_hour"}}`, secs)
}

func TestAJobTheClaudeLimitStoppedIsReportedAsLimitedWithItsResetTime(t *testing.T) {
	t.Parallel()
	reset := time.Now().Add(2 * time.Hour).Unix()
	// Without a session there is nothing to resume, so the limit ends the job.
	env := newEnv(t, limitSandbox([]string{rejectedAt(reset)}, "", 1), newJob())

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.True(t, got.limited)
	assert.False(t, got.succeeded)
	assert.Equal(t, time.Unix(reset, 0).UTC(), got.resetsAt)
	assert.Contains(t, got.outcome,
		"Stopped: the Claude usage limit was reached; it resets at")
	assert.Empty(t, got.prURL)
}

func TestALimitWithoutAResetTimeIsStillALimit(t *testing.T) {
	t.Parallel()
	env := newEnv(t, limitSandbox([]string{
		`{"type":"result","is_error":true,"result":"Claude AI usage limit reached"}`,
	}, "", 1), newJob())

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.True(t, got.limited)
	assert.True(t, got.resetsAt.IsZero())
	assert.Equal(t, "Stopped: the Claude usage limit was reached.", got.outcome)
}

func TestACleanExitWithNoOutcomeAfterALimitIsStillLimited(t *testing.T) {
	t.Parallel()
	env := newEnv(t, limitSandbox([]string{rejectedAt(time.Now().Add(time.Hour).Unix())},
		"", 0), newJob())

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.True(t, env.api.done()[0].limited)
}

func TestARejectionTheAgentWorkedPastToAFinishedOutcomeIsNotAStop(t *testing.T) {
	t.Parallel()
	env := newEnv(t, limitSandbox([]string{rejectedAt(time.Now().Add(time.Hour).Unix())},
		"Did it.\nPR title: Fix it", 0), newJob())

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.False(t, got.limited, "the job finished its work")
	assert.True(t, got.succeeded)
}

func TestAWarningOrAnOrdinaryFailureIsNotALimit(t *testing.T) {
	t.Parallel()
	warning := fmt.Sprintf(`{"type":"rate_limit_event","rate_limit_info":`+
		`{"status":"allowed_warning","resetsAt":%d}}`, time.Now().Add(time.Hour).Unix())
	env := newEnv(t, limitSandbox([]string{warning}, "", 1), newJob())

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.False(t, got.limited)
	assert.Contains(t, got.outcome, "The agent exited with status 1")
}

func TestAnOpenCodeJobIsNeverReportedAsClaudeLimited(t *testing.T) {
	t.Parallel()
	job := newJob()
	env := newEnv(t, limitSandbox([]string{rejectedAt(time.Now().Add(time.Hour).Unix())},
		"", 1), job)

	env.runner.Harness = jobloop.OpenCode{Model: "vendor/model", Provider: ""}
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.False(t, env.api.done()[0].limited)
}

func TestALimitLineWithoutATrailingNewlineIsStillSeen(t *testing.T) {
	t.Parallel()
	reset := time.Now().Add(time.Hour).Unix()
	env := newEnv(t, func(_ context.Context, spec jobloop.SandboxSpec) (int, error) {
		// The CLI's last line, cut off without a newline.
		_, _ = io.WriteString(spec.Log, rejectedAt(reset))
		return 1, nil
	}, newJob())

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.True(t, got.limited)
	assert.Equal(t, time.Unix(reset, 0).UTC(), got.resetsAt)
}

func TestASandboxFailureIsNotHiddenBehindAnEarlierRejection(t *testing.T) {
	t.Parallel()
	env := newEnv(t, func(_ context.Context, spec jobloop.SandboxSpec) (int, error) {
		_, _ = io.WriteString(spec.Log, rejectedAt(time.Now().Add(time.Hour).Unix())+"\n")
		return -1, errors.New("the VM died")
	}, newJob())

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.False(t, got.limited, "the real error is what the owner needs to see")
	assert.Contains(t, got.outcome, "The sandbox could not run the job: the VM died")
}

func TestAJobContinuingALimitedOneTakesOverItsUnpushedClone(t *testing.T) {
	t.Parallel()
	const firstID = "99999999-8888-7777-6666-555555555555"
	first := newJob()
	first.ID = firstID
	second := newJob()
	second.ResumeSessionID = "sess-9"
	var sawWork bool
	env := newEnv(t, func(ctx context.Context, spec jobloop.SandboxSpec) (int, error) {
		if _, err := os.Stat(filepath.Join(spec.CloneDir, "agent.txt")); err == nil {
			sawWork = true
			return 0, nil
		}
		// The first attempt commits before the limit hits.
		commitFile(spec.CloneDir, "agent.txt", "work")
		return limitSandbox([]string{
			`{"type":"system","session_id":"sess-9"}`,
			rejectedAt(time.Now().Add(time.Hour).Unix()),
		}, "", 1)(ctx, spec)
	}, first, second)

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	_, err = env.runner.Next(context.Background())
	require.NoError(t, err)

	assert.True(t, env.api.done()[0].limited)
	assert.True(t, sawWork, "the continuing job found the earlier work in its clone")
}

func TestALimitContinuationRunsOnOpenCodeWithAFreshSession(t *testing.T) {
	t.Parallel()
	const claudeSession = "97bd675c-283d-4010-befa-d52272f84bef"
	first := newJob()
	first.ID = "99999999-8888-7777-6666-555555555555"
	second := newJob()
	// The server hands the continuation the session the limit stopped.
	second.ResumeSessionID = claudeSession
	var sawWork bool
	env := newEnv(t, func(ctx context.Context, spec jobloop.SandboxSpec) (int, error) {
		if _, err := os.Stat(filepath.Join(spec.CloneDir, "agent.txt")); err == nil {
			sawWork = true
			_, _ = io.WriteString(spec.Log,
				`{"type":"step_start","sessionID":"ses_42","part":{}}`+"\n")
			commitFile(spec.CloneDir, "fix.txt", "fixed")
			_ = os.WriteFile(filepath.Join(spec.OutcomeDir, "outcome.md"),
				[]byte("Fixed."), 0o644)
			return 0, nil
		}
		commitFile(spec.CloneDir, "agent.txt", "work")
		return limitSandbox([]string{
			`{"type":"system","session_id":"` + claudeSession + `"}`,
			rejectedAt(time.Now().Add(time.Hour).Unix()),
		}, "", 1)(ctx, spec)
	}, first, second)

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	require.True(t, env.api.done()[0].limited)

	// The Mac switched to OpenCode after the limit; the Claude session cannot be
	// resumed, so the job continues on the branch with a fresh session.
	env.runner.Harness = jobloop.OpenCode{Model: "vendor/model", Provider: ""}
	_, err = env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[1]
	assert.True(t, got.succeeded, got.outcome)
	assert.NotContains(t, got.outcome, "Refused")
	assert.Equal(t, "ses_42", got.session)
	assert.True(t, sawWork, "the continuation kept the limited job's clone")
	require.Len(t, env.sandbox.specs, 2)
	assert.NotContains(t, env.sandbox.specs[1].Command, claudeSession,
		"a session of the other harness is not resumed")
}
