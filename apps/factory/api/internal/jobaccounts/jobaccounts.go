// Package jobaccounts is who a job is on the board. A job has a token of its own,
// which works while it runs; jobs from before that had an agent account each.
package jobaccounts

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database"
)

const (
	humanPrefix = string(domain.ActorHuman) + ":"
	agentPrefix = string(domain.ActorAgent) + ":"
)

// Tokens makes the token a job reaches the board with. It is optional: without it
// a job can't reach the board.
type Tokens interface {
	// Issue makes the token of one job: the board, and with monitoring also reading
	// the monitoring.
	Issue(jobID uuid.UUID, monitoring bool) (string, error)
}

// Store knows the agent accounts, among them those of jobs from before the tokens.
type Store interface {
	RevokeForJob(ctx context.Context, jobID uuid.UUID) error
	ActiveJobs(ctx context.Context) ([]uuid.UUID, error)
	ScopeOf(ctx context.Context, userID uuid.UUID) (*Scope, error)
	// OwnerNames maps each account's user to the name of the person who owns it,
	// or "" when that person can't be resolved. Unknown users are left out.
	OwnerNames(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]string, error)
	// PersonNames maps each person to their name. Unknown people are left out.
	PersonNames(ctx context.Context, userIDs []string) (map[string]string, error)
}

// Jobs looks up the jobs the accounts belong to.
type Jobs interface {
	Get(ctx context.Context, id uuid.UUID) (*domain.Job, error)
	Running(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error)
	// StartedBy maps each job to the actor that started it. Unknown ids are left out.
	StartedBy(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

// Accounts tells jobs apart from agents. tokens and store may be nil.
type Accounts struct {
	tokens Tokens
	store  Store
	jobs   Jobs
}

// New returns who the jobs are, with tokens from tokens.
func New(tokens Tokens, store Store, jobs Jobs) *Accounts {
	return &Accounts{tokens: tokens, store: store, jobs: jobs}
}

// Enabled reports whether jobs get a token.
func (a *Accounts) Enabled() bool { return a.tokens != nil }

// Issue makes a claimed job's token. Only a routine reads the monitoring.
func (a *Accounts) Issue(job *domain.Job) (string, error) {
	return a.tokens.Issue(job.ID, job.IsRoutine())
}

// Running reports whether the job runs now, and so whether its token counts.
func (a *Accounts) Running(ctx context.Context, jobID uuid.UUID) (bool, error) {
	running, err := a.jobs.Running(ctx, []uuid.UUID{jobID})
	return len(running) == 1, err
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

// TaskScope is the one task the caller may act on, or nil when it has no such limit
// (a person's agent account). A routine's job has uuid.Nil.
func (a *Accounts) TaskScope(
	ctx context.Context,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	job, err := a.jobOf(ctx, userID)
	if err != nil {
		return nil, err
	}
	if job != nil {
		return &job.TaskID, nil
	}
	scope, err := a.scopeOf(ctx, userID)
	if err != nil || scope == nil {
		return nil, err
	}
	return &scope.TaskID, nil
}

// JobOf is the job the caller is, or nil when it isn't a job.
func (a *Accounts) JobOf(
	ctx context.Context,
	userID uuid.UUID,
) (*domain.Job, error) {
	if job, err := a.jobOf(ctx, userID); err != nil || job != nil {
		return job, err
	}
	scope, err := a.scopeOf(ctx, userID)
	if err != nil || scope == nil {
		return nil, err
	}
	return a.jobs.Get(ctx, scope.JobID)
}

// jobOf finds a job by the ID its token gave it.
func (a *Accounts) jobOf(ctx context.Context, id uuid.UUID) (*domain.Job, error) {
	job, err := a.jobs.Get(ctx, id)
	if errors.Is(err, database.ErrResourceNotFound) {
		return nil, nil //nolint:nilnil // no job is an answer, not an error
	}
	return job, err
}

// scopeOf is the scope of an account from before the tokens.
func (a *Accounts) scopeOf(ctx context.Context, userID uuid.UUID) (*Scope, error) {
	if a.store == nil {
		return nil, nil //nolint:nilnil // no scope is an answer, not an error
	}
	return a.store.ScopeOf(ctx, userID)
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
	names := a.ownerNames(ctx, ids)
	for id, actor := range byID {
		owner := names[id]
		if owner == "" {
			owner = "unknown owner"
		}
		out[actor] = actor + " (agent of " + owner + ")"
	}
	return out
}

// ownerNames is who each agent or job acts for. A failed lookup leaves names out.
func (a *Accounts) ownerNames(
	ctx context.Context, ids []uuid.UUID,
) map[uuid.UUID]string {
	names := map[uuid.UUID]string{}
	if agents, err := a.store.OwnerNames(ctx, ids); err == nil {
		maps.Copy(names, agents)
	}
	startedBy, err := a.jobs.StartedBy(ctx, ids)
	if err != nil {
		return names
	}
	starters := map[uuid.UUID]string{}
	for job, actor := range startedBy {
		if person, isPerson := strings.CutPrefix(actor, humanPrefix); isPerson {
			starters[job] = person
		}
	}
	people, err := a.store.PersonNames(ctx, slices.Collect(maps.Values(starters)))
	if err != nil {
		return names
	}
	for job, person := range starters {
		names[job] = people[person]
	}
	return names
}
