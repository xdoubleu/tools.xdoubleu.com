package jobloop_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

func TestPullNumberReadsTheTrailingNumber(t *testing.T) {
	n, ok := jobloop.PullNumber("https://github.com/o/r/pull/42")
	assert.True(t, ok)
	assert.Equal(t, 42, n)
	_, ok = jobloop.PullNumber("https://github.com/o/r/issues/42")
	assert.False(t, ok)
}

func TestFindLineTakesTheLastMatch(t *testing.T) {
	got, ok := jobloop.FindLine("Blocked: a\nx\n  Blocked: b \n", "Blocked:")
	assert.True(t, ok)
	assert.Equal(t, "b", got)
	_, ok = jobloop.FindLine("none", "Blocked:")
	assert.False(t, ok)
}

func TestWaitingOnListsTasksOnceAndPrefersWaitingOn(t *testing.T) {
	assert.Equal(t, []string{"T-6", "T-8"},
		jobloop.WaitingOn("Waiting-on: T-6, T-8, T-6"))
	assert.Equal(t, []string{"T-1"}, jobloop.WaitingOn("Blocked-by: T-1"))
	assert.Equal(t, []string{"T-2"}, jobloop.WaitingOn("Blocked-by: T-1\nWaiting-on: T-2"))
	assert.Nil(t, jobloop.WaitingOn("nothing"))
}

func TestCheckRoutineRefusesWhatTheRunnerDoesNotAllow(t *testing.T) {
	ok := func() *jobloop.ClaimedJob {
		j := new(jobloop.ClaimedJob)
		j.Routine, j.Branch = "noop", "agent/routine-noop"
		return j
	}
	assert.NoError(t, jobloop.CheckRoutine(ok()))
	p, found := jobloop.RoutinePrompt("noop", noRepo)
	assert.True(t, found)
	assert.Contains(t, p, "# Routine: noop")

	for name, mutate := range map[string]func(*jobloop.ClaimedJob){
		"name":    func(j *jobloop.ClaimedJob) { j.Routine = "nope" },
		"task":    func(j *jobloop.ClaimedJob) { j.TaskID = "T-1" },
		"branch":  func(j *jobloop.ClaimedJob) { j.Branch = "agent/x" },
		"session": func(j *jobloop.ClaimedJob) { j.ResumeSessionID = "s" },
	} {
		j := ok()
		mutate(j)
		assert.ErrorIs(t, jobloop.CheckRoutine(j), jobloop.ErrRefused, name)
	}
}

func TestChatGoneMeansTheServerRefusesTheRunner(t *testing.T) {
	assert.True(t, jobloop.ChatGone(&jobloop.DialError{Status: http.StatusUnauthorized}))
	assert.True(t, jobloop.ChatGone(&jobloop.DialError{Status: http.StatusForbidden}))
	assert.True(t, jobloop.ChatGone(&jobloop.DialError{Status: http.StatusNotFound}))
	assert.False(t, jobloop.ChatGone(&jobloop.DialError{Status: http.StatusBadGateway}))
	assert.False(t, jobloop.ChatGone(assert.AnError))
	assert.Contains(t, (&jobloop.DialError{Status: 403}).Error(), "403")
}

func TestUnauthenticatedIsTheServersCode(t *testing.T) {
	rejected := &jobloop.Error{Code: "unauthenticated", Message: ""}
	failed := &jobloop.Error{Code: "internal", Message: ""}
	assert.True(t, jobloop.Unauthenticated(rejected))
	assert.False(t, jobloop.Unauthenticated(failed))
	assert.False(t, jobloop.Unauthenticated(assert.AnError))
	assert.Equal(t, "server: c: m", (&jobloop.Error{Code: "c", Message: "m"}).Error())
}

func TestPentestEnvNamesEachSecretsVariable(t *testing.T) {
	assert.Equal(t, "PENTEST_EMAIL", jobloop.PentestEnv()[jobloop.SecretPentestEmail])
	assert.Len(t, jobloop.PentestEnv(), 3)
}

func TestSleepCtxReturnsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	jobloop.SleepCtx(ctx, time.Hour)
	assert.Less(t, time.Since(start), time.Minute)
	jobloop.SleepCtx(context.Background(), time.Millisecond)
}

func TestEveryRoutineThisMacRunsHasAPrompt(t *testing.T) {
	for _, name := range []string{
		"noop", "nightly-maintenance-sweep", "posthog-ux-discovery", "prod-pentest",
		"red-pr-repair", "factory-retro", "board-hygiene",
	} {
		p, ok := jobloop.RoutinePrompt(name, jobloop.RoutineRepo{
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
		body, ok := jobloop.RoutinePrompt(name, noRepo)
		assert.True(t, ok, name)
		for _, own := range []string{"tools.xdoubleu.com", "tools-apps", "web/", "epic:"} {
			assert.NotContains(t, body, own, name)
		}
	}
}

func TestBlockedLineIgnoresNone(t *testing.T) {
	nones := []string{"Blocked: none", "Blocked: None.", "x\nBlocked: none. "}
	for _, none := range nones {
		_, ok := jobloop.BlockedLine(none)
		assert.False(t, ok, none)
	}
	got, ok := jobloop.BlockedLine("Blocked: no go mod cache")
	assert.True(t, ok)
	assert.Equal(t, "no go mod cache", got)
}

//nolint:gochecknoglobals //test fixture
var noRepo = jobloop.RoutineRepo{Owner: "", Name: "", DefaultBranch: ""}
