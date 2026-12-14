package services

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
)

const (
	// maxRunnerJobs bounds what a runner may ask for.
	maxRunnerJobs = 8
)

// HoldHeartbeat records that the runner is alive, holds the call open for hold so
// the runner needs no inbound port, then records it again and returns how many
// jobs wait for a runner. A hold cut short by ctx returns 0.
func (s *JobService) HoldHeartbeat(
	ctx context.Context,
	runnerID uuid.UUID,
	version string,
	repos []string,
	reported bool,
	jobsOff string,
	hold time.Duration,
) (int, error) {
	if err := s.runners.Touch(ctx, runnerID, version, repos, reported); err != nil {
		return 0, err
	}
	// A failed note must not fail the heartbeat that keeps the runner online.
	_ = s.runners.SetJobsOff(ctx, runnerID, jobsOff)
	timer := time.NewTimer(hold)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
		return 0, nil
	}
	if err := s.runners.Touch(ctx, runnerID, version, repos, reported); err != nil {
		return 0, err
	}
	// A failed count must not fail the heartbeat that keeps the runner online; the
	// watchdog reads 0 as nothing waiting.
	queued, _ := s.QueuedCount(ctx)
	return queued, nil
}

// ClaimJob starts the oldest queued job for the runner, waiting up to hold, and
// looking again only when a write may have made work claimable and once at the
// deadline. It returns
// nil when the hold ends, or ctx is done, with nothing to claim.
func (s *JobService) ClaimJob(
	ctx context.Context,
	runnerID uuid.UUID,
	maxJobs int,
	harness models.Harness,
	model string,
	hold time.Duration,
) (*ClaimedJob, error) {
	// A claiming runner is a live one, whether or not its heartbeat is running.
	if err := s.runners.Touch(ctx, runnerID, "", nil, false); err != nil {
		return nil, err
	}
	timedOut := false
	maxJobs = min(maxJobs, maxRunnerJobs)
	// The sweep and pick-up bookkeeping runs once per hold, not on every poll.
	if err := s.PrepareClaim(ctx, runnerID, maxJobs, harness, model); err != nil {
		return nil, err
	}
	timer := time.NewTimer(hold)
	defer timer.Stop()
	for {
		// Take the channel before looking, so a write in between still wakes us.
		woken := s.wake.channel()
		claimed, err := s.ClaimQueued(ctx, runnerID, maxJobs, harness, model)
		if err != nil || claimed != nil || timedOut {
			return claimed, err
		}
		select {
		case <-woken:
		case <-timer.C:
			// One last look at the deadline, in case a write went unannounced.
			timedOut = true
		case <-ctx.Done():
			return nil, nil //nolint:nilnil // an empty hold is an answer, not an error
		}
	}
}
