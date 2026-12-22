package jobloop

import (
	"context"
	"time"
)

// LoopForTest runs the job loop with a stubbed sleep and a ticking clock.
func (r *JobRunner) LoopForTest(
	ctx context.Context,
	sleep func(context.Context, time.Duration),
	now func() time.Time,
) error {
	return r.loop(ctx, Clock{Sleep: sleep, Now: now})
}

// PullRequestTextForTest is the title and body of a job's pull request.
func PullRequestTextForTest(
	outcome string,
	job *ClaimedJob,
	server string,
) (string, string) {
	return pullRequestText(outcome, job, server)
}

// PushEnvForTest is the environment a push carries its token in.
func PushEnvForTest(token string) []string { return pushEnv(token) }

// NeutralizeForTest defuses mentions and closing keywords in agent text.
func NeutralizeForTest(text string) string { return neutralize(text) }

// ScrubForTest removes a token from text.
func ScrubForTest(text, token string) string { return scrub(text, token) }

// FlakeProblemForTest runs the sandbox-fix diff check.
func FlakeProblemForTest(files []string) error {
	return flakeProblem(files)
}

// RetriesOf is a finished job's repeated attempts by cause.
func RetriesOf(e JobEnd) map[string]int { return e.Times.Retries }

// NewPhaseTimings builds phase times for tests.
func NewPhaseTimings(
	agent, publish, ci, merge time.Duration,
	retries map[string]int,
) *PhaseTimes {
	return &PhaseTimes{
		Agent: agent, Gates: 0, Publish: publish, CI: ci, Merge: merge,
		Retries: retries,
	}
}

// LeakSlotForTest counts a job slot no job holds.
func (r *JobRunner) LeakSlotForTest() { r.slots.Add(1) }

// EnvironmentFailure exposes environmentFailure to the tests.
func EnvironmentFailure(text string, setupOnly bool) string {
	return environmentFailure(text, setupOnly)
}

// HoldClaimsForTest holds claims as a usage limit does.
func (r *JobRunner) HoldClaimsForTest(t time.Time) { r.holdClaims(t) }

// SlotsAtForTest is how many jobs may run at now.
func (r *JobRunner) SlotsAtForTest(now time.Time) int { return r.slotsAt(now) }

// SyncScriptForTest is the base-sync script the job VM runs.
func SyncScriptForTest() string { return syncScript }
