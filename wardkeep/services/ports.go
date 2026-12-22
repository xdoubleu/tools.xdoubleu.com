package services

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
)

// The storage each service uses, declared here and implemented by
// internal/repositories.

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
	Chats     ChatStore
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
