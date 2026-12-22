package services

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/internal/platform/factory/internal/models"
)

// The storage each service uses, declared here and implemented by
// internal/repositories.

// TaskStore is the storage of tasks and their comments.
type TaskStore interface {
	AddComment(
		ctx context.Context,
		taskID uuid.UUID,
		author string,
		body string,
	) (*models.Comment, error)
	BlockPickup(
		ctx context.Context,
		id uuid.UUID,
		reason string,
	) (*models.Task, error)
	ByKeys(
		ctx context.Context,
		ids []uuid.UUID,
		numbers []int64,
	) ([]models.Task, error)
	Comments(
		ctx context.Context,
		taskID uuid.UUID,
	) ([]models.Comment, error)
	Create(
		ctx context.Context,
		t models.Task,
		actor models.Actor,
	) (*models.Task, error)
	Find(
		ctx context.Context,
		f models.TaskFilter,
	) ([]models.Task, error)
	Get(ctx context.Context, id uuid.UUID) (*models.Task, error)
	List(
		ctx context.Context,
		query string,
	) ([]models.Task, error)
	MergedBetween(
		ctx context.Context,
		from, to time.Time,
	) ([]models.Task, error)
	Move(
		ctx context.Context,
		id uuid.UUID,
		status models.Status,
	) (*models.Task, error)
	// ClaimReporterNotice atomically marks the reporter of a Done task as told
	// and returns them; false when there is none or they were already told.
	ClaimReporterNotice(ctx context.Context, id uuid.UUID) (string, bool, error)
	// SetReporter records the user whose report filed the task.
	SetReporter(ctx context.Context, id uuid.UUID, userID string) error
	NextReady(ctx context.Context) (*models.PickupCandidate, error)
	NoteAutoPickupOff(ctx context.Context) error
	Resolve(ctx context.Context, ref string) (uuid.UUID, error)
	SetLabels(
		ctx context.Context,
		id uuid.UUID,
		labels []string,
	) error
	SetMergeSHA(
		ctx context.Context,
		id uuid.UUID,
		sha string,
	) error
	// ClearWait ends a task's wait; a task without one is left alone.
	ClearWait(ctx context.Context, id uuid.UUID) error
	SetWait(
		ctx context.Context,
		id uuid.UUID,
		w models.WaitParams,
		actor models.Actor,
	) error
	Statuses(
		ctx context.Context,
		ids []uuid.UUID,
	) (map[uuid.UUID]models.Status, error)
	Update(
		ctx context.Context,
		t models.Task,
		actor models.Actor,
	) (*models.Task, error)
	AllMerged(ctx context.Context, numbers []int64) (bool, error)
}

// RepoStore is the storage of registered repos.
type RepoStore interface {
	Create(
		ctx context.Context,
		repo models.Repo,
	) (*models.Repo, error)
	Get(
		ctx context.Context,
		id uuid.UUID,
	) (*models.Repo, error)
	// List returns the active repos; an archived one is only reachable by Get.
	List(ctx context.Context) ([]models.Repo, error)
	Update(
		ctx context.Context,
		repo models.Repo,
	) (*models.Repo, error)
	// SetAlertSecretHash replaces the hash of the repo's alert webhook secret.
	SetAlertSecretHash(
		ctx context.Context,
		id uuid.UUID,
		hash string,
	) (*models.Repo, error)
	// Archive hides the repo, disables its routines and cancels its queued jobs.
	Archive(ctx context.Context, id uuid.UUID) (*models.Repo, error)
}

// RunnerStore is the storage of runners.
type RunnerStore interface {
	ByToken(
		ctx context.Context,
		tokenHash string,
	) (*models.Runner, error)
	Create(
		ctx context.Context,
		name, createdBy, pairingHash string,
		expiresAt time.Time,
	) (*models.Runner, error)
	List(ctx context.Context) ([]models.Runner, error)
	Pair(
		ctx context.Context,
		pairingHash, tokenHash, version string,
	) (*models.Runner, error)
	Revoke(
		ctx context.Context,
		id uuid.UUID,
	) (*models.Runner, error)
	SetJobsOff(ctx context.Context, id uuid.UUID, reason string) error
	SetMaxJobs(
		ctx context.Context,
		id uuid.UUID,
		maxJobs int,
	) error
	Touch(
		ctx context.Context,
		id uuid.UUID,
		version string,
	) error
}

// JobStore is the storage of jobs.
type JobStore interface {
	ActiveLimit(ctx context.Context) (*time.Time, error)
	AnyRunning(ctx context.Context) (bool, error)
	ByTask(
		ctx context.Context,
		taskID uuid.UUID,
	) ([]models.Job, error)
	Active(ctx context.Context) ([]models.Job, error)
	CancelForTask(
		ctx context.Context,
		taskID uuid.UUID,
	) (*models.Job, error)
	CancelRoutine(
		ctx context.Context,
		repoID uuid.UUID,
		routine string,
	) (*models.Job, error)
	// CheckIn returns the job's pending nudge and clears it.
	CheckIn(
		ctx context.Context,
		id uuid.UUID,
		sessionID string,
	) (string, error)
	// SetNudge queues a nudge for a running job unless sig is that of the last
	// one queued; it reports whether it queued.
	SetNudge(
		ctx context.Context,
		id uuid.UUID,
		nudge, sig string,
	) (bool, error)
	Claim(
		ctx context.Context,
		runnerID uuid.UUID,
		maxJobs int,
		harness models.Harness,
		model string,
		skipClaude bool,
	) (*models.Job, error)
	Complete(
		ctx context.Context,
		id uuid.UUID,
		status models.JobStatus,
		outcome, sessionID, prURL string,
		runnerID uuid.UUID,
		limited bool,
		limitResetsAt *time.Time,
	) (*models.Job, error)
	CountQueued(ctx context.Context) (int, error)
	Create(
		ctx context.Context,
		j models.Job,
	) (*models.Job, error)
	ExpireLost(
		ctx context.Context,
		cutoff time.Time,
	) ([]models.Job, error)
	FailedSince(
		ctx context.Context,
		since time.Time,
		limit int,
	) ([]models.Job, error)
	FailureCounts(
		ctx context.Context,
		since, stuckBefore time.Time,
	) (models.FailureCounts, error)
	Get(ctx context.Context, id uuid.UUID) (*models.Job, error)
	LastForRoutine(
		ctx context.Context,
		repoID uuid.UUID,
		routine string,
	) (*models.Job, error)
	MarkPullRequestPolled(
		ctx context.Context,
		id uuid.UUID,
	) error
	OldestQueued(ctx context.Context) (*models.Job, error)
	RecordFinishedBy(
		ctx context.Context,
		id, runnerID uuid.UUID,
		harness models.Harness,
		model string,
	) error
	RecordTimings(
		ctx context.Context,
		id, runnerID uuid.UUID,
		t models.JobTimings,
	) error
	Running(
		ctx context.Context,
		ids []uuid.UUID,
	) ([]uuid.UUID, error)
	SetPullRequestStatus(
		ctx context.Context,
		id uuid.UUID,
		state, ci, review string,
	) error
	SetSlackThread(
		ctx context.Context,
		id uuid.UUID,
		channel, ts string,
	) error
	Stats(ctx context.Context, since time.Time) (*models.FactoryJobStats, error)
	SucceededSince(
		ctx context.Context,
		repoID uuid.UUID,
		since time.Time,
	) ([]models.Job, error)
	WithOpenPullRequest(
		ctx context.Context,
		limit int,
	) ([]models.Job, error)
	WithPullRequest(
		ctx context.Context,
		ids []uuid.UUID,
	) (map[uuid.UUID]bool, error)
}

// JobEventStore is the storage of job events.
type JobEventStore interface {
	After(
		ctx context.Context,
		jobID uuid.UUID,
		afterSeq, limit int,
	) ([]models.JobEvent, error)
	Append(
		ctx context.Context,
		jobID uuid.UUID,
		seqs []int32,
		kinds, payloads []string,
	) error
	DeleteBefore(
		ctx context.Context,
		cutoff time.Time,
	) (int64, error)
	Last(
		ctx context.Context,
		jobID uuid.UUID,
		limit int,
	) ([]models.JobEvent, error)
}

// SettingsStore is the storage of factory settings.
type SettingsStore interface {
	ImageDigest(ctx context.Context) (string, error)
	PathRulesBackfilled(ctx context.Context) (bool, error)
	PickupPaused(ctx context.Context) (bool, error)
	SetImageDigest(ctx context.Context, digest string) error
	SetPathRulesBackfilled(ctx context.Context) error
	SetPickupPaused(ctx context.Context, paused bool) error
}

// LinkedPullRequestStore is the storage of pull requests linked to tasks.
type LinkedPullRequestStore interface {
	ByTask(
		ctx context.Context,
		taskID uuid.UUID,
	) ([]models.LinkedPullRequest, error)
	Open(
		ctx context.Context,
		limit int,
	) ([]models.LinkedPullRequest, error)
	// TasksForURLs maps each pull request url to the tasks linked to it, whether
	// their bodies name one or not.
	TasksForURLs(ctx context.Context, urls []string) (map[string][]uuid.UUID, error)
	Upsert(
		ctx context.Context,
		p models.LinkedPullRequest,
	) error
	UpsertMany(
		ctx context.Context,
		ps []models.LinkedPullRequest,
	) error
}

// LingeringPullRequestStore is the storage of armed same-repo pull requests.
type LingeringPullRequestStore interface {
	// ReplaceMany does Replace for each repo of the map in one statement: it
	// records the armed pull requests as read, and forgets the repo's rows for
	// any other.
	ReplaceMany(
		ctx context.Context,
		byRepo map[uuid.UUID][]models.LingeringPullRequest,
	) error
	// Tried is the head each pull request of a repo had when a fix job was last
	// queued for it, by url.
	Tried(
		ctx context.Context,
		repoID uuid.UUID,
	) (map[string]string, error)
	MarkTried(
		ctx context.Context,
		url, head string,
	) error
	MarkFailed(
		ctx context.Context,
		url, head string,
	) error
	// Gating lists the lingering pull requests that hold auto pickup: those with
	// no failed fix at their head.
	Gating(ctx context.Context) ([]models.LingeringPullRequest, error)
}

// RoutineStore is the storage of scheduled routines, each keyed by repo and name.
type RoutineStore interface {
	Delete(
		ctx context.Context,
		repoID uuid.UUID,
		name string,
	) (*models.Routine, error)
	Due(ctx context.Context) ([]models.Routine, error)
	Get(
		ctx context.Context,
		repoID uuid.UUID,
		name string,
	) (*models.Routine, error)
	List(ctx context.Context) ([]models.Routine, error)
	Save(
		ctx context.Context,
		routine models.Routine,
	) (*models.Routine, error)
}

// Stores is the storage the services are built on.
type Stores struct {
	Tasks     TaskStore
	Repos     RepoStore
	Runners   RunnerStore
	Jobs      JobStore
	Events    JobEventStore
	Settings  SettingsStore
	Linked    LinkedPullRequestStore
	Lingering LingeringPullRequestStore
	Routines  RoutineStore
	CI        CIAgreementStore
}

// CIAgreementStore keeps the local-ci and ci-pass verdicts per commit.
type CIAgreementStore interface {
	Record(
		ctx context.Context,
		owner, repo, sha string,
		local, passed bool,
	) (models.CIVerdicts, bool, error)
}
