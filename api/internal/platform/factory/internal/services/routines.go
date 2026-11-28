package services

import (
	"context"
	"errors"
	"regexp"
	"strconv"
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

// SaveRoutine creates a routine or changes its repo, flag and interval. Enabling a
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
	if _, err := s.repos.Get(ctx, in.RepoID); err != nil {
		return nil, err
	}
	routine, err := s.routines.Save(ctx, models.Routine{
		Name: in.Name, RepoID: in.RepoID, Enabled: in.Enabled,
		IntervalMinutes: in.IntervalMinutes, CreatedAt: time.Time{},
		UpdatedBy: actor.String(), LastJob: nil,
	})
	if err != nil {
		return nil, err
	}
	state := "disabled"
	if routine.Enabled {
		state = "enabled, every " + strconv.Itoa(routine.IntervalMinutes) + " minutes"
	}
	s.say.say(ctx, ":gear: Routine "+routine.Name+" was saved by "+actor.Name()+
		" ("+state+").")
	return routine, nil
}

// DeleteRoutine removes a routine and cancels its queued or running job. Past jobs
// keep their routine name. Only who may manage routines may.
func (s *JobService) DeleteRoutine(
	ctx context.Context,
	actor models.Actor,
	name string,
) error {
	if !actor.CanManageRoutines() {
		return forbidden("only an admin or an agent can delete a routine")
	}
	if _, err := s.routines.Get(ctx, name); err != nil {
		return err
	}
	job, err := s.jobs.CancelRoutine(ctx, name)
	if err != nil && !errors.Is(err, database.ErrResourceNotFound) {
		return err
	}
	if job != nil {
		s.revokeAccount(ctx, job.ID)
	}
	if _, err = s.routines.Delete(ctx, name); err != nil {
		return err
	}
	s.say.say(ctx, ":wastebasket: Routine "+name+" was deleted by "+actor.Name()+".")
	return nil
}

// ListRoutines returns every routine with its newest job.
func (s *JobService) ListRoutines(ctx context.Context) ([]models.Routine, error) {
	list, err := s.routines.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		last, lastErr := s.jobs.LastForRoutine(ctx, list[i].Name)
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

// RunRoutine queues a job for the routine now, by hand, even when it is disabled
// or unscheduled. The job is attributed to the actor. Only who may manage
// routines may.
func (s *JobService) RunRoutine(
	ctx context.Context,
	actor models.Actor,
	name string,
) (*models.Job, error) {
	if !actor.CanManageRoutines() {
		return nil, forbidden("only an admin or an agent can run a routine")
	}
	routine, err := s.routines.Get(ctx, name)
	if err != nil {
		return nil, err
	}
	job, err := s.queueRoutine(ctx, routine, actor.String())
	if err == nil && actor.Via != "" {
		s.say.say(ctx, ":arrow_forward: Routine "+name+" was run by "+actor.Name()+".")
	}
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
	job, err := s.jobs.Create(ctx, models.Job{
		ID: uuid.Nil, Kind: "", TaskID: uuid.Nil, TaskNumber: 0, Routine: routine.Name,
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

// StopRoutine cancels the routine's queued or running job. A running job's runner
// learns of it on its next check-in. Only who may manage routines may.
func (s *JobService) StopRoutine(
	ctx context.Context,
	actor models.Actor,
	name string,
) (*models.Job, error) {
	if !actor.CanManageRoutines() {
		return nil, forbidden("only an admin or an agent can stop a routine")
	}
	job, err := s.jobs.CancelRoutine(ctx, name)
	if errors.Is(err, database.ErrResourceNotFound) {
		return nil, conflict("this routine has no queued or running job")
	}
	if err != nil {
		return nil, err
	}
	s.revokeAccount(ctx, job.ID)
	s.say.say(ctx, ":octagonal_sign: Routine "+name+" was stopped by "+actor.Name()+".")
	return job, nil
}

// endRoutine announces how a routine's job ended; it has no task to comment on.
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
		s.say.say(ctx, ":hourglass_flowing_sand: Claude's usage limit stopped routine "+
			job.Routine+limitUntil(job.LimitResetsAt))
	case succeeded:
		s.say.say(ctx, ":white_check_mark: Routine "+job.Routine+" ran: "+
			escape(firstLine(outcome)))
	default:
		s.say.say(ctx, ":x: Routine "+job.Routine+" failed: "+
			escape(firstLine(outcome)))
	}
}

// githubAuthor is who a job a GitHub event queued is attributed to.
const githubAuthor = "system:github"

// RedPRRoutine is the routine a failed CI run queues.
const RedPRRoutine = "red-pr-repair"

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
	routine, err := s.routines.Get(ctx, RedPRRoutine)
	if errors.Is(err, database.ErrResourceNotFound) {
		return false, nil
	}
	if err != nil || !routine.Enabled {
		return false, err
	}
	repo, err := s.repos.Get(ctx, routine.RepoID)
	if err != nil {
		return false, err
	}
	if !strings.EqualFold(repo.Owner, run.Owner) ||
		!strings.EqualFold(repo.Name, run.Name) {
		return false, nil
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
