package services

import (
	"context"
	"errors"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
)

// endRoutine tells Slack only of a routine that failed or hit a runner fault; a
// run, or a usage limit that lifts on its own, stays quiet.
func (s *JobService) endRoutine(
	ctx context.Context,
	job *domain.Job,
	succeeded bool,
	outcome string,
) {
	s.threadReply(ctx, job, endReply(job, succeeded, outcome))
	switch {
	case isEnvFault(outcome):
		s.say.say(ctx, ":wrench: Routine "+job.Routine+": "+escape(firstLine(outcome)))
	case job.Limited:
		s.requeueLimitedRoutine(ctx, job)
	case succeeded:
	default:
		s.say.say(ctx, ":x: Routine "+job.Routine+" failed: "+
			escape(firstLine(outcome)))
	}
}

// requeueLimitedRoutine queues the routine again, with the alert that queued it,
// so a run the usage limit stopped waits out the limit in the queue.
func (s *JobService) requeueLimitedRoutine(ctx context.Context, job *domain.Job) {
	routine, err := s.routines.Get(ctx, job.RepoID, job.Routine)
	if err == nil {
		_, err = s.routines.Create(ctx, routine, job.CreatedBy,
			job.AlertKey, job.AlertContext)
	}
	if err != nil && !errors.Is(err, domain.ErrConflict) {
		s.say.say(ctx, ":x: Routine "+job.Routine+
			" stopped at the usage limit and couldn't be queued again: "+escape(err.Error()))
	}
}
