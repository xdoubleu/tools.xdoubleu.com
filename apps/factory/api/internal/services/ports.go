package services

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
)

// The storage each service uses, declared here and implemented by
// internal/repositories.

// TaskStore is the storage of tasks and their comments.
type TaskStore interface {
	taskReader
	taskWriter
	taskWaits
	taskReporters
}

// taskReader reads tasks.
type taskReader interface {
	ByKeys(
		ctx context.Context,
		ids []uuid.UUID,
		numbers []int64,
	) ([]domain.Task, error)
	Find(
		ctx context.Context,
		f domain.TaskFilter,
	) ([]domain.Task, error)
	Get(ctx context.Context, id uuid.UUID) (*domain.Task, error)
	List(
		ctx context.Context,
		query string,
	) ([]domain.Task, error)
	MergedBetween(
		ctx context.Context,
		from, to time.Time,
	) ([]domain.Task, error)
	AllMerged(ctx context.Context, numbers []int64) (bool, error)
	NextReady(ctx context.Context) (*domain.PickupCandidate, error)
	Statuses(
		ctx context.Context,
		ids []uuid.UUID,
	) (map[uuid.UUID]domain.Status, error)
	Comments(
		ctx context.Context,
		taskID uuid.UUID,
	) ([]domain.Comment, error)
}

// taskWriter changes tasks.
type taskWriter interface {
	Create(
		ctx context.Context,
		t domain.Task,
		actor domain.Actor,
	) (*domain.Task, error)
	Update(
		ctx context.Context,
		t domain.Task,
		actor domain.Actor,
	) (*domain.Task, error)
	Move(
		ctx context.Context,
		id uuid.UUID,
		status domain.Status,
	) (*domain.Task, error)
	Resolve(ctx context.Context, ref string) (uuid.UUID, error)
	SetLabels(
		ctx context.Context,
		id uuid.UUID,
		labels []string,
	) error
	AddComment(
		ctx context.Context,
		taskID uuid.UUID,
		author string,
		body string,
	) (*domain.Comment, error)
	SetMergeSHA(
		ctx context.Context,
		id uuid.UUID,
		sha string,
	) error
}

// taskWaits holds tasks back from pickup.
type taskWaits interface {
	BlockPickup(
		ctx context.Context,
		id uuid.UUID,
		reason string,
	) (*domain.Task, error)
	SetWait(
		ctx context.Context,
		id uuid.UUID,
		w domain.WaitParams,
		actor domain.Actor,
	) error
	// ClearWait ends a task's wait; a task without one is left alone.
	ClearWait(ctx context.Context, id uuid.UUID) error
	NoteAutoPickupOff(ctx context.Context) error
}

// taskReporters keeps who reported a task and whether they were told.
type taskReporters interface {
	// SetReporter records the user whose report filed the task.
	SetReporter(ctx context.Context, id uuid.UUID, userID string) error
	// ClaimReporterNotice atomically marks the reporter of a Done task as told
	// and returns them; false when there is none or they were already told.
	ClaimReporterNotice(ctx context.Context, id uuid.UUID) (string, bool, error)
}

// RepoStore is the storage of registered repos.
type RepoStore interface {
	Create(
		ctx context.Context,
		repo domain.Repo,
	) (*domain.Repo, error)
	Get(
		ctx context.Context,
		id uuid.UUID,
	) (*domain.Repo, error)
	// List returns the active repos; an archived one is only reachable by Get.
	List(ctx context.Context) ([]domain.Repo, error)
	Update(
		ctx context.Context,
		repo domain.Repo,
	) (*domain.Repo, error)
	// SetAlertSecretHash replaces the hash of the repo's alert webhook secret.
	SetAlertSecretHash(
		ctx context.Context,
		id uuid.UUID,
		hash string,
	) (*domain.Repo, error)
	// Archive hides the repo, disables its routines and cancels its queued jobs.
	Archive(ctx context.Context, id uuid.UUID) (*domain.Repo, error)
}

// RunnerStore is the storage of runners.
type RunnerStore interface {
	ByToken(
		ctx context.Context,
		tokenHash string,
	) (*domain.Runner, error)
	Create(
		ctx context.Context,
		name, createdBy, pairingHash string,
		expiresAt time.Time,
	) (*domain.Runner, error)
	List(ctx context.Context) ([]domain.Runner, error)
	Pair(
		ctx context.Context,
		pairingHash, tokenHash, version string,
	) (*domain.Runner, error)
	Revoke(
		ctx context.Context,
		id uuid.UUID,
	) (*domain.Runner, error)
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
	jobReader
	jobLifecycle
	jobPullRequests
	jobReporting
}

// jobReader reads jobs.
type jobReader interface {
	ByTask(
		ctx context.Context,
		taskID uuid.UUID,
	) ([]domain.Job, error)
	Active(ctx context.Context) ([]domain.Job, error)
	Get(ctx context.Context, id uuid.UUID) (*domain.Job, error)
	ActiveLimit(ctx context.Context) (*time.Time, error)
	AnyRunning(ctx context.Context) (bool, error)
	Running(
		ctx context.Context,
		ids []uuid.UUID,
	) ([]uuid.UUID, error)
	CountQueued(ctx context.Context) (int, error)
	OldestQueued(ctx context.Context) (*domain.Job, error)
	LastForRoutine(
		ctx context.Context,
		repoID uuid.UUID,
		routine string,
	) (*domain.Job, error)
}

// jobLifecycle moves a job from queued to finished.
type jobLifecycle interface {
	Create(
		ctx context.Context,
		j domain.Job,
	) (*domain.Job, error)
	Claim(
		ctx context.Context,
		runnerID uuid.UUID,
		maxJobs int,
		harness domain.Harness,
		model string,
		skipClaude bool,
	) (*domain.Job, error)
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
	Complete(
		ctx context.Context,
		id uuid.UUID,
		status domain.JobStatus,
		outcome, sessionID, prURL string,
		runnerID uuid.UUID,
		limited bool,
		limitResetsAt *time.Time,
	) (*domain.Job, error)
	ExpireLost(
		ctx context.Context,
		cutoff time.Time,
	) ([]domain.Job, error)
	CancelForTask(
		ctx context.Context,
		taskID uuid.UUID,
	) (*domain.Job, error)
	CancelRoutine(
		ctx context.Context,
		repoID uuid.UUID,
		routine string,
	) (*domain.Job, error)
	RecordFinishedBy(
		ctx context.Context,
		id, runnerID uuid.UUID,
		harness domain.Harness,
		model string,
	) error
}

// jobPullRequests follows a job's pull request.
type jobPullRequests interface {
	WithOpenPullRequest(
		ctx context.Context,
		limit int,
	) ([]domain.Job, error)
	WithPullRequest(
		ctx context.Context,
		ids []uuid.UUID,
	) (map[uuid.UUID]bool, error)
	SetPullRequestStatus(
		ctx context.Context,
		id uuid.UUID,
		state, ci, review string,
	) error
	MarkPullRequestPolled(
		ctx context.Context,
		id uuid.UUID,
	) error
}

// jobReporting records and reports how jobs went.
type jobReporting interface {
	RecordTimings(
		ctx context.Context,
		id, runnerID uuid.UUID,
		t domain.JobTimings,
	) error
	Stats(ctx context.Context, since time.Time) (*domain.FactoryJobStats, error)
	FailedSince(
		ctx context.Context,
		since time.Time,
		limit int,
	) ([]domain.Job, error)
	SucceededSince(
		ctx context.Context,
		repoID uuid.UUID,
		since time.Time,
	) ([]domain.Job, error)
	FailureCounts(
		ctx context.Context,
		since, stuckBefore time.Time,
	) (domain.FailureCounts, error)
	SetSlackThread(
		ctx context.Context,
		id uuid.UUID,
		channel, ts string,
	) error
}

// JobEventStore is the storage of job events.
type JobEventStore interface {
	After(
		ctx context.Context,
		jobID uuid.UUID,
		afterSeq, limit int,
	) ([]domain.JobEvent, error)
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
	) ([]domain.JobEvent, error)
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
	) ([]domain.LinkedPullRequest, error)
	Open(
		ctx context.Context,
		limit int,
	) ([]domain.LinkedPullRequest, error)
	// TasksForURLs maps each pull request url to the tasks linked to it, whether
	// their bodies name one or not.
	TasksForURLs(ctx context.Context, urls []string) (map[string][]uuid.UUID, error)
	Upsert(
		ctx context.Context,
		p domain.LinkedPullRequest,
	) error
	UpsertMany(
		ctx context.Context,
		ps []domain.LinkedPullRequest,
	) error
}

// LingeringPullRequestStore is the storage of armed same-repo pull requests.
type LingeringPullRequestStore interface {
	// ReplaceMany does Replace for each repo of the map in one statement: it
	// records the armed pull requests as read, and forgets the repo's rows for
	// any other.
	ReplaceMany(
		ctx context.Context,
		byRepo map[uuid.UUID][]domain.LingeringPullRequest,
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
	Gating(ctx context.Context) ([]domain.LingeringPullRequest, error)
}

// RoutineStore is the storage of scheduled routines, each keyed by repo and name.
type RoutineStore interface {
	Delete(
		ctx context.Context,
		repoID uuid.UUID,
		name string,
	) (*domain.Routine, error)
	Due(ctx context.Context) ([]domain.Routine, error)
	Get(
		ctx context.Context,
		repoID uuid.UUID,
		name string,
	) (*domain.Routine, error)
	List(ctx context.Context) ([]domain.Routine, error)
	Save(
		ctx context.Context,
		routine domain.Routine,
	) (*domain.Routine, error)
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
	) (domain.CIVerdicts, bool, error)
}
