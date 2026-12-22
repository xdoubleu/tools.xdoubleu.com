package services

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/internal/kit/database"
	"tools.xdoubleu.com/internal/platform/factory/internal/models"
)

const (
	// scheduleAuthor is who a job the schedule queued is attributed to.
	scheduleAuthor = "system:schedule"
	// maxRoutineInterval is a month, in minutes.
	maxRoutineInterval = 31 * 24 * 60
)

var routineNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

// RoutineInput is the editable part of a routine.
type RoutineInput struct {
	Name            string
	RepoID          uuid.UUID
	Enabled         bool
	IntervalMinutes int
}

// routineBranch is the branch a routine's job works on in the runner's clone. It
// is never pushed.
func routineBranch(name string) string {
	return "agent/routine-" + name
}

// routinePrompt is what the server asks for; the runner builds its own from the
// routine's name, so this only says what the job is on the board.
func routinePrompt(name string) string {
	return "# Routine: " + name
}

// SaveRoutine creates a repo's routine or changes its flag and interval. Enabling a
// routine is the approval for it to run unattended, so only who may move a task
// to Ready may, an admin or an agent. The change is announced
// with its author.
func (s *JobService) SaveRoutine(
	ctx context.Context,
	actor models.Actor,
	in RoutineInput,
) (*models.Routine, error) {
	if !actor.CanManageRoutines() {
		return nil, forbidden("only an admin or an agent can change a routine")
	}
	if !routineNamePattern.MatchString(in.Name) {
		return nil, badRequest("a routine name is lower-case letters, digits and dashes")
	}
	if in.IntervalMinutes < 0 || in.IntervalMinutes > maxRoutineInterval {
		return nil, badRequest("the interval must be between 0 and a month")
	}
	repo, err := s.repos.Get(ctx, in.RepoID)
	if err != nil {
		return nil, err
	}
	if in.Enabled {
		if err = activeRepo(repo); err != nil {
			return nil, err
		}
	}
	routine, err := s.routines.Save(ctx, models.Routine{
		Name: in.Name, RepoID: in.RepoID, Enabled: in.Enabled,
		IntervalMinutes: in.IntervalMinutes, CreatedAt: time.Time{},
		UpdatedBy: actor.String(), LastJob: nil,
	})
	if err != nil {
		return nil, err
	}
	return routine, nil
}

// repoByName is the active repo with the owner and name, case-insensitively; nil
// when there is none.
func (s *JobService) repoByName(
	ctx context.Context,
	owner, name string,
) (*models.Repo, error) {
	repos, err := s.repos.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range repos {
		if strings.EqualFold(repos[i].Owner, owner) &&
			strings.EqualFold(repos[i].Name, name) {
			return &repos[i], nil
		}
	}
	return nil, nil //nolint:nilnil // no such repo is not an error
}

// DeleteRoutine removes a repo's routine and cancels its queued or running job.
// Past jobs keep their routine name. Only who may manage routines may.
func (s *JobService) DeleteRoutine(
	ctx context.Context,
	actor models.Actor,
	repoID uuid.UUID,
	name string,
) error {
	if !actor.CanManageRoutines() {
		return forbidden("only an admin or an agent can delete a routine")
	}
	if _, err := s.routines.Get(ctx, repoID, name); err != nil {
		return err
	}
	job, err := s.jobs.CancelRoutine(ctx, repoID, name)
	if err != nil && !errors.Is(err, database.ErrResourceNotFound) {
		return err
	}
	if job != nil {
		s.revokeAccount(ctx, job.ID)
	}
	if _, err = s.routines.Delete(ctx, repoID, name); err != nil {
		return err
	}
	return nil
}

// ListRoutines returns every routine with its newest job.
func (s *JobService) ListRoutines(ctx context.Context) ([]models.Routine, error) {
	list, err := s.routines.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		last, lastErr := s.jobs.LastForRoutine(ctx, list[i].RepoID, list[i].Name)
		if errors.Is(lastErr, database.ErrResourceNotFound) {
			continue
		}
		if lastErr != nil {
			return nil, lastErr
		}
		list[i].LastJob = last
	}
	return list, nil
}

// RunRoutine queues a job for the repo's routine now, by hand, even when it is
// disabled or unscheduled. The job is attributed to the actor. Only who may manage
// routines may.
func (s *JobService) RunRoutine(
	ctx context.Context,
	actor models.Actor,
	repoID uuid.UUID,
	name string,
) (*models.Job, error) {
	if !actor.CanManageRoutines() {
		return nil, forbidden("only an admin or an agent can run a routine")
	}
	routine, err := s.routines.Get(ctx, repoID, name)
	if err != nil {
		return nil, err
	}
	job, err := s.queueRoutine(ctx, routine, actor.String())
	return job, err
}

// queueRoutine adds the routine's job; one already queued or running is a conflict.
func (s *JobService) queueRoutine(
	ctx context.Context,
	routine *models.Routine,
	createdBy string,
) (*models.Job, error) {
	return s.createRoutineJob(ctx, routine, createdBy, "", "")
}

// createRoutineJob is queueRoutine for a job that may carry the alert that
// queued it.
func (s *JobService) createRoutineJob(
	ctx context.Context,
	routine *models.Routine,
	createdBy, alertKey, alertContext string,
) (*models.Job, error) {
	repo, err := s.repos.Get(ctx, routine.RepoID)
	if err != nil {
		return nil, err
	}
	if err = activeRepo(repo); err != nil {
		return nil, err
	}
	job, err := s.jobs.Create(ctx, models.Job{
		ID: uuid.Nil, TaskID: uuid.Nil, TaskNumber: 0, Routine: routine.Name,
		RepoID: repo.ID, Harness: "", Model: "",
		Prompt: routinePrompt(routine.Name), Status: "",
		Branch: routineBranch(routine.Name), SessionID: "", Outcome: "",
		ParentJobID: nil, PRURL: "", RunnerID: nil, PRState: "", PRCI: "",
		PRReview: "", CreatedBy: createdBy, CreatedAt: time.Time{},
		Limited: false, LimitResetsAt: nil,
		FinishedHarness: "", FinishedModel: "",
		AlertKey: alertKey, AlertContext: alertContext,
		SlackChannel: "", SlackThreadTS: "",
		StartedAt: nil, LastCheckIn: nil, FinishedAt: nil,
	})
	if errors.Is(err, database.ErrResourceConflict) {
		return nil, conflict("this routine already has a job queued or running")
	}
	return job, err
}

// EnqueueDueRoutines queues a job for each enabled routine whose interval has run
// out and that has none queued or running, so runs missed while no runner was
// online coalesce into one. Nothing is queued while the board is paused.
func (s *JobService) EnqueueDueRoutines(ctx context.Context) error {
	paused, err := s.settings.PickupPaused(ctx)
	if err != nil || paused {
		return err
	}
	due, err := s.routines.Due(ctx)
	if err != nil {
		return err
	}
	var firstErr error
	for i := range due {
		// A job that appeared since the query is the one the routine was due for.
		_, queueErr := s.queueRoutine(ctx, &due[i], scheduleAuthor)
		if queueErr != nil && !isConflict(queueErr) && firstErr == nil {
			firstErr = queueErr
		}
	}
	return firstErr
}

func isConflict(err error) bool {
	return errors.Is(err, ErrConflict)
}

// StopRoutine cancels the repo's routine's queued or running job. A running job's
// runner learns of it on its next check-in. Only who may manage routines may.
func (s *JobService) StopRoutine(
	ctx context.Context,
	actor models.Actor,
	repoID uuid.UUID,
	name string,
) (*models.Job, error) {
	if !actor.CanManageRoutines() {
		return nil, forbidden("only an admin or an agent can stop a routine")
	}
	job, err := s.jobs.CancelRoutine(ctx, repoID, name)
	if errors.Is(err, database.ErrResourceNotFound) {
		return nil, conflict("this routine has no queued or running job")
	}
	if err != nil {
		return nil, err
	}
	s.revokeAccount(ctx, job.ID)
	return job, nil
}

// endRoutine tells Slack only of a routine that failed or hit a runner fault; a
// run, or a usage limit that lifts on its own, stays quiet.
func (s *JobService) endRoutine(
	ctx context.Context,
	job *models.Job,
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
func (s *JobService) requeueLimitedRoutine(ctx context.Context, job *models.Job) {
	routine, err := s.routines.Get(ctx, job.RepoID, job.Routine)
	if err == nil {
		_, err = s.createRoutineJob(ctx, routine, job.CreatedBy,
			job.AlertKey, job.AlertContext)
	}
	if err != nil && !isConflict(err) {
		s.say.say(ctx, ":x: Routine "+job.Routine+
			" stopped at the usage limit and couldn't be queued again: "+escape(err.Error()))
	}
}

// githubAuthor is who a job a GitHub event queued is attributed to.
const githubAuthor = "system:github"

// RedPRRoutine is the routine a failed CI run queues.
const RedPRRoutine = models.RedPRRoutine

// FailedRun is a CI run that finished red, from a workflow_run event.
type FailedRun struct {
	Owner, Name string
	Branch      string
	ByBot       bool
}

// QueueRedPRRepair queues red-pr-repair for a failed run on its repo's default
// branch, on a branch with the repo's red-PR prefix, or started by a bot. The
// routine must be enabled, its approval. A job already queued or running absorbs
// the event. It reports whether a job was queued.
func (s *JobService) QueueRedPRRepair(
	ctx context.Context,
	run FailedRun,
) (bool, error) {
	repo, err := s.repoByName(ctx, run.Owner, run.Name)
	if err != nil || repo == nil {
		return false, err
	}
	routine, err := s.routines.Get(ctx, repo.ID, RedPRRoutine)
	if errors.Is(err, database.ErrResourceNotFound) {
		return false, nil
	}
	if err != nil || !routine.Enabled {
		return false, err
	}
	prefixed := repo.RedPRBranchPrefix != "" &&
		strings.HasPrefix(run.Branch, repo.RedPRBranchPrefix)
	if run.Branch != repo.DefaultBranch && !prefixed && !run.ByBot {
		return false, nil
	}
	_, err = s.queueRoutine(ctx, routine, githubAuthor)
	if isConflict(err) {
		return false, nil
	}
	return err == nil, err
}
