// Package jobaccounts is the agent account each job runs as: made when the job
// is claimed, ended when it stops.
package jobaccounts

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
)

const (
	shortJobIDLen = 8
	humanPrefix   = string(domain.ActorHuman) + ":"
	agentPrefix   = string(domain.ActorAgent) + ":"
)

// Scope is the one job and task an agent account was made for.
type Scope struct {
	JobID  uuid.UUID
	TaskID uuid.UUID
}

// Store makes and ends the agent account a job runs as. It is
// optional: without it a job gets no MCP identity.
type Store interface {
	CreateForJob(
		ctx context.Context,
		createdBy, name string,
		scope Scope,
	) (clientID, secret string, err error)
	RevokeForJob(ctx context.Context, jobID uuid.UUID) error
	ActiveJobs(ctx context.Context) ([]uuid.UUID, error)
	ScopeOf(ctx context.Context, userID uuid.UUID) (*Scope, error)
	// UserForJob is the user of the job's account, revoked or not; false when the
	// job has none.
	UserForJob(ctx context.Context, jobID uuid.UUID) (uuid.UUID, bool, error)
	// OwnerNames maps each account's user to the name of the person who owns it,
	// or "" when that person can't be resolved. Unknown users are left out.
	OwnerNames(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]string, error)
}

// Jobs looks up the jobs the accounts belong to.
type Jobs interface {
	Get(ctx context.Context, id uuid.UUID) (*domain.Job, error)
	Running(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error)
}

// Accounts manages the jobs' agent accounts. It is optional: over a nil store a
// job gets no MCP identity.
type Accounts struct {
	store Store
	jobs  Jobs
	// system owns the account of a job no person started.
	system string
}

// New returns the job accounts over store, which may be nil.
func New(store Store, jobs Jobs, system string) *Accounts {
	return &Accounts{store: store, jobs: jobs, system: system}
}

// Enabled reports whether jobs get an account.
func (a *Accounts) Enabled() bool { return a.store != nil }

// owner is the person responsible for a job's agent account: whoever started
// the job. Only a job no person started (auto-pickup, a requeue, a routine)
// falls back to the factory itself.
func (a *Accounts) owner(job *domain.Job) string {
	if strings.HasPrefix(job.CreatedBy, humanPrefix) {
		return job.CreatedBy
	}
	return a.system
}

// Issue gives a claimed job its own agent account and returns its client
// credentials.
func (a *Accounts) Issue(
	ctx context.Context,
	job *domain.Job,
) (string, string, error) {
	name := "job #" + job.ID.String()[:shortJobIDLen] + " · " +
		string(job.Harness)
	return a.store.CreateForJob(ctx, a.owner(job), name,
		Scope{JobID: job.ID, TaskID: job.TaskID})
}

// Revoke ends a finished job's account. A failure is left for the sweep,
// which runs on the next claim and the next board read.
func (a *Accounts) Revoke(ctx context.Context, jobID uuid.UUID) {
	if a.store != nil {
		_ = a.store.RevokeForJob(ctx, jobID)
	}
}

// Sweep ends the accounts of jobs that are no longer running: one a
// revoke missed, or a job that was lost or stopped. The secret stays valid until
// then, so this runs wherever jobs are swept.
func (a *Accounts) Sweep(ctx context.Context) {
	if a.store == nil {
		return
	}
	active, err := a.store.ActiveJobs(ctx)
	if err != nil || len(active) == 0 {
		return
	}
	running, err := a.jobs.Running(ctx, active)
	if err != nil {
		return
	}
	for _, id := range active {
		if !slices.Contains(running, id) {
			_ = a.store.RevokeForJob(ctx, id)
		}
	}
}

// TaskScope is the one task the user's account may act on, or nil when it has
// no such limit (a person's account, or none).
func (a *Accounts) TaskScope(
	ctx context.Context,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	if a.store == nil {
		return nil, nil //nolint:nilnil // no scope is an answer, not an error
	}
	scope, err := a.store.ScopeOf(ctx, userID)
	if err != nil || scope == nil {
		return nil, err
	}
	return &scope.TaskID, nil
}

// JobOf is the job the user's account was made for, or nil when it is not a
// job's account.
func (a *Accounts) JobOf(
	ctx context.Context,
	userID uuid.UUID,
) (*domain.Job, error) {
	if a.store == nil {
		return nil, nil //nolint:nilnil // no job is an answer, not an error
	}
	scope, err := a.store.ScopeOf(ctx, userID)
	if err != nil || scope == nil {
		return nil, err
	}
	return a.jobs.Get(ctx, scope.JobID)
}

// ActorLabels maps each agent actor ("agent:<user id>") to the actor followed by
// its owner, so a reader sees which person the agent acts for. An owner that
// can't be resolved reads "unknown owner" rather than nothing. Other actors are
// left out.
func (a *Accounts) ActorLabels(
	ctx context.Context,
	actors []string,
) map[string]string {
	out := map[string]string{}
	if a.store == nil {
		return out
	}
	ids := []uuid.UUID{}
	byID := map[uuid.UUID]string{}
	for _, actor := range actors {
		id, err := uuid.Parse(strings.TrimPrefix(actor, agentPrefix))
		if !strings.HasPrefix(actor, agentPrefix) || err != nil {
			continue
		}
		if _, seen := byID[id]; !seen {
			byID[id] = actor
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return out
	}
	// A failed lookup labels every agent with an unknown owner.
	names, _ := a.store.OwnerNames(ctx, ids)
	for id, actor := range byID {
		owner := names[id]
		if owner == "" {
			owner = "unknown owner"
		}
		out[actor] = actor + " (agent of " + owner + ")"
	}
	return out
}
