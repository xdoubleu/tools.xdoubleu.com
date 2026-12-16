package runner_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/wardkeep/runner"
)

func TestPullNumberReadsTheTrailingNumber(t *testing.T) {
	n, ok := runner.PullNumber("https://github.com/o/r/pull/42")
	assert.True(t, ok)
	assert.Equal(t, 42, n)
	_, ok = runner.PullNumber("https://github.com/o/r/issues/42")
	assert.False(t, ok)
}

func TestFindLineTakesTheLastMatch(t *testing.T) {
	got, ok := runner.FindLine("Blocked: a\nx\n  Blocked: b \n", "Blocked:")
	assert.True(t, ok)
	assert.Equal(t, "b", got)
	_, ok = runner.FindLine("none", "Blocked:")
	assert.False(t, ok)
}

func TestWaitingOnListsTasksOnceAndPrefersWaitingOn(t *testing.T) {
	assert.Equal(t, []string{"T-6", "T-8"},
		runner.WaitingOn("Waiting-on: T-6, T-8, T-6"))
	assert.Equal(t, []string{"T-1"}, runner.WaitingOn("Blocked-by: T-1"))
	assert.Equal(t, []string{"T-2"}, runner.WaitingOn("Blocked-by: T-1\nWaiting-on: T-2"))
	assert.Nil(t, runner.WaitingOn("nothing"))
}

func TestCheckRoutineRefusesWhatTheRunnerDoesNotAllow(t *testing.T) {
	ok := func() *runner.ClaimedJob {
		j := new(runner.ClaimedJob)
		j.Routine, j.Branch = "noop", "agent/routine-noop"
		return j
	}
	assert.NoError(t, runner.CheckRoutine(ok()))
	p, found := runner.RoutinePrompt("noop", noRepo)
	assert.True(t, found)
	assert.Contains(t, p, "# Routine: noop")

	for name, mutate := range map[string]func(*runner.ClaimedJob){
		"name":    func(j *runner.ClaimedJob) { j.Routine = "nope" },
		"task":    func(j *runner.ClaimedJob) { j.TaskID = "T-1" },
		"branch":  func(j *runner.ClaimedJob) { j.Branch = "agent/x" },
		"session": func(j *runner.ClaimedJob) { j.ResumeSessionID = "s" },
	} {
		j := ok()
		mutate(j)
		assert.ErrorIs(t, runner.CheckRoutine(j), runner.ErrRefused, name)
	}
}

func TestChatGoneMeansTheServerRefusesTheRunner(t *testing.T) {
	assert.True(t, runner.ChatGone(&runner.DialError{Status: http.StatusUnauthorized}))
	assert.True(t, runner.ChatGone(&runner.DialError{Status: http.StatusForbidden}))
	assert.True(t, runner.ChatGone(&runner.DialError{Status: http.StatusNotFound}))
	assert.False(t, runner.ChatGone(&runner.DialError{Status: http.StatusBadGateway}))
	assert.False(t, runner.ChatGone(assert.AnError))
	assert.Contains(t, (&runner.DialError{Status: 403}).Error(), "403")
}

func TestUnauthenticatedIsTheServersCode(t *testing.T) {
	rejected := &runner.Error{Code: "unauthenticated", Message: ""}
	failed := &runner.Error{Code: "internal", Message: ""}
	assert.True(t, runner.Unauthenticated(rejected))
	assert.False(t, runner.Unauthenticated(failed))
	assert.False(t, runner.Unauthenticated(assert.AnError))
	assert.Equal(t, "server: c: m", (&runner.Error{Code: "c", Message: "m"}).Error())
}

func TestPentestEnvNamesEachSecretsVariable(t *testing.T) {
	assert.Equal(t, "PENTEST_EMAIL", runner.PentestEnv()[runner.SecretPentestEmail])
	assert.Len(t, runner.PentestEnv(), 3)
}

func TestSleepCtxReturnsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	runner.SleepCtx(ctx, time.Hour)
	assert.Less(t, time.Since(start), time.Minute)
	runner.SleepCtx(context.Background(), time.Millisecond)
}

func TestEveryRoutineThisMacRunsHasAPrompt(t *testing.T) {
	for _, name := range []string{
		"noop", "nightly-maintenance-sweep", "posthog-ux-discovery", "prod-pentest",
		"red-pr-repair", "factory-retro", "board-hygiene",
	} {
		p, ok := runner.RoutinePrompt(name, runner.RoutineRepo{
			Owner: "acme", Name: "shop", DefaultBranch: "trunk",
		})
		assert.True(t, ok, name)
		assert.Contains(t, p, "# Routine: "+name)
		assert.Contains(t, p, "acme/shop (default branch trunk)")
	}
}

func TestSharedRoutinePromptsNameNothingOfThisRepo(t *testing.T) {
	for _, name := range []string{
		"nightly-maintenance-sweep", "factory-retro", "board-hygiene", "red-pr-repair",
	} {
		body, ok := runner.RoutinePrompt(name, noRepo)
		assert.True(t, ok, name)
		for _, own := range []string{"tools.xdoubleu.com", "tools-apps", "web/", "epic:"} {
			assert.NotContains(t, body, own, name)
		}
	}
}

func TestBlockedLineIgnoresNone(t *testing.T) {
	nones := []string{"Blocked: none", "Blocked: None.", "x\nBlocked: none. "}
	for _, none := range nones {
		_, ok := runner.BlockedLine(none)
		assert.False(t, ok, none)
	}
	got, ok := runner.BlockedLine("Blocked: no go mod cache")
	assert.True(t, ok)
	assert.Equal(t, "no go mod cache", got)
}

//nolint:gochecknoglobals //test fixture
var noRepo = runner.RoutineRepo{Owner: "", Name: "", DefaultBranch: ""}
