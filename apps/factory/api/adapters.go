package factory

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/factory/api/internal/jobaccounts"
	"tools.xdoubleu.com/platform/api/identity/agentaccounts"
	"tools.xdoubleu.com/platform/api/identity/jobtokens"
	"tools.xdoubleu.com/platform/api/mcptools"
)

// JobTokens signs the token of one job, with only these permissions.
type JobTokens interface {
	Issue(jobID uuid.UUID, permissions ...string) (string, error)
}

// boardApp is the app whose permission the board tools need.
const boardApp = "factory"

// tokensPort says what a job may do.
type tokensPort struct{ tokens JobTokens }

// adaptTokens is nil for no tokens.
func adaptTokens(tokens JobTokens) jobaccounts.Tokens {
	if tokens == nil {
		return nil
	}
	return tokensPort{tokens: tokens}
}

func (p tokensPort) Issue(jobID uuid.UUID, monitoring bool) (string, error) {
	permissions := []string{jobtokens.Write(boardApp)}
	if monitoring {
		permissions = append(permissions, jobtokens.Read(mcptools.ObservabilityGrant))
	}
	return p.tokens.Issue(jobID, permissions...)
}

// JobAccounts knows the agent accounts, among them those of jobs from before the
// tokens.
type JobAccounts interface {
	RevokeForJob(ctx context.Context, jobID uuid.UUID) error
	ActiveJobs(ctx context.Context) ([]uuid.UUID, error)
	ScopeOf(ctx context.Context, userID uuid.UUID) (*agentaccounts.Scope, error)
	OwnerNames(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]string, error)
	PersonNames(ctx context.Context, userIDs []string) (map[string]string, error)
}

// accountsPort adapts the agent accounts store to the services' port.
type accountsPort struct{ accounts JobAccounts }

var _ jobaccounts.Store = accountsPort{nil}

// adaptAccounts is nil for no store.
func adaptAccounts(accounts JobAccounts) jobaccounts.Store {
	if accounts == nil {
		return nil
	}
	return accountsPort{accounts: accounts}
}

func (p accountsPort) RevokeForJob(ctx context.Context, jobID uuid.UUID) error {
	return p.accounts.RevokeForJob(ctx, jobID)
}

func (p accountsPort) ActiveJobs(ctx context.Context) ([]uuid.UUID, error) {
	return p.accounts.ActiveJobs(ctx)
}

func (p accountsPort) ScopeOf(
	ctx context.Context,
	userID uuid.UUID,
) (*jobaccounts.Scope, error) {
	scope, err := p.accounts.ScopeOf(ctx, userID)
	if err != nil || scope == nil {
		return nil, err
	}
	return &jobaccounts.Scope{JobID: scope.JobID, TaskID: scope.TaskID}, nil
}

func (p accountsPort) OwnerNames(
	ctx context.Context,
	userIDs []uuid.UUID,
) (map[uuid.UUID]string, error) {
	return p.accounts.OwnerNames(ctx, userIDs)
}

func (p accountsPort) PersonNames(
	ctx context.Context,
	userIDs []string,
) (map[string]string, error) {
	return p.accounts.PersonNames(ctx, userIDs)
}

// JobRunning reports whether the job runs now, and so whether its token counts.
func (a *Factory) JobRunning(ctx context.Context, jobID uuid.UUID) (bool, error) {
	return a.services.Accounts.Running(ctx, jobID)
}
