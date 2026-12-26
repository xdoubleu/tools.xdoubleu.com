package services

import (
	"context"
	"errors"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/apps/factory/api/internal/slacktext"
)

// endReply is the last reply of a job's thread.
func endReply(job *domain.Job, succeeded bool, outcome string) string {
	switch {
	case succeeded:
		return ":white_check_mark: Resolved: " + slacktext.Escape(firstLine(outcome))
	case job.Limited:
		return ":hourglass_flowing_sand: Stopped by the usage limit."
	default:
		return ":x: The routine failed: " + slacktext.Escape(firstLine(outcome))
	}
}

// endRoutine tells Slack only of a routine that failed or hit a runner fault; a
// run, or a usage limit that lifts on its own, stays quiet.
func (s *JobService) endRoutine(
	ctx context.Context,
	job *domain.Job,
	succeeded bool,
	outcome string,
) {
	s.alerting.Reply(ctx, job, endReply(job, succeeded, outcome))
	switch {
	case isEnvFault(outcome):
		s.say.say(ctx, ":wrench: Routine "+job.Routine+": "+
			slacktext.Escape(firstLine(outcome)))
	case job.Limited:
		s.requeueLimitedRoutine(ctx, job)
	case succeeded:
	default:
		s.say.say(ctx, ":x: Routine "+job.Routine+" failed: "+
			slacktext.Escape(firstLine(outcome)))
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
			" stopped at the usage limit and couldn't be queued again: "+
			slacktext.Escape(err.Error()))
	}
}
