package services

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
)

// JobStore is every job role, for the callers that hand them out: New and the
// contract suite. Services take the roles.
type JobStore interface {
	JobReader
	JobQueue
	JobQueueState
	JobHistory
	JobRecords
	JobPullRequests
}

// JobReader looks jobs up.
type JobReader interface {
	Active(ctx context.Context) ([]models.Job, error)
	ByTask(
		ctx context.Context,
		taskID uuid.UUID,
	) ([]models.Job, error)
	Get(ctx context.Context, id uuid.UUID) (*models.Job, error)
	Running(
		ctx context.Context,
		ids []uuid.UUID,
	) ([]uuid.UUID, error)
}

// JobQueue takes a job from queued to finished.
type JobQueue interface {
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
	Create(
		ctx context.Context,
		j models.Job,
	) (*models.Job, error)
	ExpireLost(
		ctx context.Context,
		cutoff time.Time,
	) ([]models.Job, error)
	ExpirePinned(
		ctx context.Context,
		cutoff time.Time,
	) ([]models.Job, error)
}

// JobQueueState tells why queued jobs are or are not starting.
type JobQueueState interface {
	ActiveLimit(ctx context.Context) (*time.Time, error)
	AnyRunning(ctx context.Context) (bool, error)
	CountQueued(ctx context.Context) (int, error)
	OldestQueued(ctx context.Context) (*models.Job, error)
}

// JobHistory reads how past jobs went.
type JobHistory interface {
	FailedSince(
		ctx context.Context,
		since time.Time,
		limit int,
	) ([]models.Job, error)
	FailureCounts(
		ctx context.Context,
		since, stuckBefore time.Time,
	) (models.FailureCounts, error)
	LastForRoutine(
		ctx context.Context,
		repoID uuid.UUID,
		routine string,
	) (*models.Job, error)
	Stats(ctx context.Context, since time.Time) (*models.FactoryJobStats, error)
	SucceededSince(
		ctx context.Context,
		repoID uuid.UUID,
		since time.Time,
	) ([]models.Job, error)
}

// JobRecords notes facts about a job that do not change its state.
type JobRecords interface {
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
	SetSlackThread(
		ctx context.Context,
		id uuid.UUID,
		channel, ts string,
	) error
}

// JobPullRequests follows the pull requests jobs opened.
type JobPullRequests interface {
	MarkPullRequestPolled(
		ctx context.Context,
		id uuid.UUID,
	) error
	SetPullRequestStatus(
		ctx context.Context,
		id uuid.UUID,
		state, ci, review string,
	) error
	WithOpenPullRequest(
		ctx context.Context,
		limit int,
	) ([]models.Job, error)
	WithPullRequest(
		ctx context.Context,
		ids []uuid.UUID,
	) (map[uuid.UUID]bool, error)
}

// jobRoles is the job storage of a JobService, one field per role.
type jobRoles struct {
	read    JobReader
	queue   JobQueue
	state   JobQueueState
	history JobHistory
	records JobRecords
	pulls   JobPullRequests
}

func newJobRoles(s JobStore) jobRoles {
	return jobRoles{read: s, queue: s, state: s, history: s, records: s, pulls: s}
}
