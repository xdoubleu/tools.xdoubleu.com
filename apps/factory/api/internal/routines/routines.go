// Package routines is a repo's scheduled, task-less jobs: saving, running and
// queueing them.
package routines

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database"
)

const (
	// scheduleAuthor is who a job the schedule queued is attributed to.
	scheduleAuthor = "system:schedule"
	// maxRoutineInterval is a month, in minutes.
	maxRoutineInterval = 31 * 24 * 60
)

var routineNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

// Store is where routines are kept.
type Store interface {
	Delete(ctx context.Context, repoID uuid.UUID, name string) (*domain.Routine, error)
	Due(ctx context.Context) ([]domain.Routine, error)
	Get(ctx context.Context, repoID uuid.UUID, name string) (*domain.Routine, error)
	List(ctx context.Context) ([]domain.Routine, error)
	Save(ctx context.Context, routine domain.Routine) (*domain.Routine, error)
}

// Jobs is what routines need of the job queue.
type Jobs interface {
	CancelRoutine(ctx context.Context, repoID uuid.UUID, name string) (*domain.Job, error)
	Create(ctx context.Context, job domain.Job) (*domain.Job, error)
	LastForRoutine(ctx context.Context, repoID uuid.UUID, name string) (*domain.Job, error)
}

// Repos is what routines need of the repo registry.
type Repos interface {
	Get(ctx context.Context, id uuid.UUID) (*domain.Repo, error)
	List(ctx context.Context) ([]domain.Repo, error)
}

// Settings tells whether the board is paused.
type Settings interface {
	PickupPaused(ctx context.Context) (bool, error)
}

// Accounts ends the account of a job that is cancelled.
type Accounts interface {
	Revoke(ctx context.Context, jobID uuid.UUID)
}

// Routines saves and queues routines.
type Routines struct {
	store    Store
	jobs     Jobs
	repos    Repos
	settings Settings
	accounts Accounts
}

// New builds the routines on their stores.
func New(
	store Store,
	jobs Jobs,
	repos Repos,
	settings Settings,
	accounts Accounts,
) *Routines {
	return &Routines{
		store: store, jobs: jobs, repos: repos, settings: settings, accounts: accounts,
	}
}

// Input is the editable part of a routine.
type Input struct {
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

// Save creates a repo's routine or changes its flag and interval. Enabling a
// routine is the approval for it to run unattended, so only who may move a task
// to Ready may, an admin or an agent. The change is announced
// with its author.
func (s *Routines) Save(
	ctx context.Context,
	actor domain.Actor,
	in Input,
) (*domain.Routine, error) {
	if !actor.CanManageRoutines() {
		return nil, domain.Forbidden("only an admin or an agent can change a routine")
	}
	if !routineNamePattern.MatchString(in.Name) {
		return nil, domain.Invalid("a routine name is lower-case letters, digits and dashes")
	}
	if in.IntervalMinutes < 0 || in.IntervalMinutes > maxRoutineInterval {
		return nil, domain.Invalid("the interval must be between 0 and a month")
	}
	repo, err := s.repos.Get(ctx, in.RepoID)
	if err != nil {
		return nil, err
	}
	if in.Enabled {
		if err = repo.CheckActive(); err != nil {
			return nil, err
		}
	}
	routine, err := s.store.Save(ctx, domain.Routine{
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
func (s *Routines) repoByName(
	ctx context.Context,
	owner, name string,
) (*domain.Repo, error) {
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

// Get is the repo's routine of that name.
func (s *Routines) Get(
	ctx context.Context,
	repoID uuid.UUID,
	name string,
) (*domain.Routine, error) {
	return s.store.Get(ctx, repoID, name)
}

// Delete removes a repo's routine and cancels its queued or running job.
// Past jobs keep their routine name. Only who may manage routines may.
func (s *Routines) Delete(
	ctx context.Context,
	actor domain.Actor,
	repoID uuid.UUID,
	name string,
) error {
	if !actor.CanManageRoutines() {
		return domain.Forbidden("only an admin or an agent can delete a routine")
	}
	if _, err := s.store.Get(ctx, repoID, name); err != nil {
		return err
	}
	job, err := s.jobs.CancelRoutine(ctx, repoID, name)
	if err != nil && !errors.Is(err, database.ErrResourceNotFound) {
		return err
	}
	if job != nil {
		s.accounts.Revoke(ctx, job.ID)
	}
	if _, err = s.store.Delete(ctx, repoID, name); err != nil {
		return err
	}
	return nil
}

// List returns every routine with its newest job.
func (s *Routines) List(ctx context.Context) ([]domain.Routine, error) {
	list, err := s.store.List(ctx)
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

// Run queues a job for the repo's routine now, by hand, even when it is
// disabled or unscheduled. The job is attributed to the actor. Only who may manage
// routines may.
func (s *Routines) Run(
	ctx context.Context,
	actor domain.Actor,
	repoID uuid.UUID,
	name string,
) (*domain.Job, error) {
	if !actor.CanManageRoutines() {
		return nil, domain.Forbidden("only an admin or an agent can run a routine")
	}
	routine, err := s.store.Get(ctx, repoID, name)
	if err != nil {
		return nil, err
	}
	job, err := s.queue(ctx, routine, actor.String())
	return job, err
}

// queue adds the routine's job with no alert.
func (s *Routines) queue(
	ctx context.Context,
	routine *domain.Routine,
	createdBy string,
) (*domain.Job, error) {
	return s.Create(ctx, routine, createdBy, "", "")
}

// Create is queue for a job that may carry the alert that
// queued it.
func (s *Routines) Create(
	ctx context.Context,
	routine *domain.Routine,
	createdBy, alertKey, alertContext string,
) (*domain.Job, error) {
	repo, err := s.repos.Get(ctx, routine.RepoID)
	if err != nil {
		return nil, err
	}
	if err = repo.CheckActive(); err != nil {
		return nil, err
	}
	job, err := s.jobs.Create(ctx, domain.Job{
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
		return nil, domain.Conflict("this routine already has a job queued or running")
	}
	return job, err
}

// EnqueueDue queues a job for each enabled routine whose interval has run
// out and that has none queued or running, so runs missed while no runner was
// online coalesce into one. Nothing is queued while the board is paused.
func (s *Routines) EnqueueDue(ctx context.Context) error {
	paused, err := s.settings.PickupPaused(ctx)
	if err != nil || paused {
		return err
	}
	due, err := s.store.Due(ctx)
	if err != nil {
		return err
	}
	var firstErr error
	for i := range due {
		// A job that appeared since the query is the one the routine was due for.
		_, queueErr := s.queue(ctx, &due[i], scheduleAuthor)
		if queueErr != nil && !isConflict(queueErr) && firstErr == nil {
			firstErr = queueErr
		}
	}
	return firstErr
}

func isConflict(err error) bool {
	return errors.Is(err, domain.ErrConflict)
}

// Stop cancels the repo's routine's queued or running job. A running job's
// runner learns of it on its next check-in. Only who may manage routines may.
func (s *Routines) Stop(
	ctx context.Context,
	actor domain.Actor,
	repoID uuid.UUID,
	name string,
) (*domain.Job, error) {
	if !actor.CanManageRoutines() {
		return nil, domain.Forbidden("only an admin or an agent can stop a routine")
	}
	job, err := s.jobs.CancelRoutine(ctx, repoID, name)
	if errors.Is(err, database.ErrResourceNotFound) {
		return nil, domain.Conflict("this routine has no queued or running job")
	}
	if err != nil {
		return nil, err
	}
	s.accounts.Revoke(ctx, job.ID)
	return job, nil
}

// GithubAuthor is who a job a GitHub event queued is attributed to.
const GithubAuthor = "system:github"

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
func (s *Routines) QueueRedPRRepair(
	ctx context.Context,
	run FailedRun,
) (bool, error) {
	repo, err := s.repoByName(ctx, run.Owner, run.Name)
	if err != nil || repo == nil {
		return false, err
	}
	routine, err := s.store.Get(ctx, repo.ID, domain.RedPRRoutine)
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
	_, err = s.queue(ctx, routine, GithubAuthor)
	if isConflict(err) {
		return false, nil
	}
	return err == nil, err
}
