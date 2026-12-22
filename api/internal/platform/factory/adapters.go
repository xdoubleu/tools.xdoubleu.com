package factory

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/internal/platform/factory/internal/repositories"
	"tools.xdoubleu.com/internal/platform/identity/agentaccounts"
	"tools.xdoubleu.com/wardkeep/githubapp"
	"tools.xdoubleu.com/wardkeep/services"
)

// GitHub is everything the factory asks of the GitHub App.
type GitHub = githubapp.API

// JobAccounts makes and ends the agent account a job runs as.
type JobAccounts interface {
	CreateForJob(
		ctx context.Context,
		createdBy, name string,
		scope agentaccounts.Scope,
	) (*agentaccounts.Account, string, error)
	RevokeForJob(ctx context.Context, jobID uuid.UUID) error
	ActiveJobs(ctx context.Context) ([]uuid.UUID, error)
	ScopeOf(ctx context.Context, userID uuid.UUID) (*agentaccounts.Scope, error)
	UserForJob(ctx context.Context, jobID uuid.UUID) (uuid.UUID, bool, error)
	OwnerNames(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]string, error)
}

// The repositories serve each storage role a service takes.
var (
	_ services.TaskReader       = (*repositories.TasksRepository)(nil)
	_ services.TaskEditor       = (*repositories.TasksRepository)(nil)
	_ services.TaskStages       = (*repositories.TasksRepository)(nil)
	_ services.TaskPickup       = (*repositories.TasksRepository)(nil)
	_ services.TaskMerges       = (*repositories.TasksRepository)(nil)
	_ services.ReporterRecorder = (*repositories.TasksRepository)(nil)
	_ services.ReporterClaims   = (*repositories.TasksRepository)(nil)
	_ services.ChatTasks        = (*repositories.TasksRepository)(nil)
	_ services.JobReader        = (*repositories.JobsRepository)(nil)
	_ services.JobQueue         = (*repositories.JobsRepository)(nil)
	_ services.JobQueueState    = (*repositories.JobsRepository)(nil)
	_ services.JobHistory       = (*repositories.JobsRepository)(nil)
	_ services.JobRecords       = (*repositories.JobsRepository)(nil)
	_ services.JobPullRequests  = (*repositories.JobsRepository)(nil)
	_ services.ChatReader       = (*repositories.ChatsRepository)(nil)
	_ services.ChatLog          = (*repositories.ChatsRepository)(nil)
	_ services.ChatLifecycle    = (*repositories.ChatsRepository)(nil)
	_ services.ChatPurger       = (*repositories.ChatsRepository)(nil)
	_ services.ChatJobs         = (*repositories.ChatsRepository)(nil)
)

func newStores(r *repositories.Repositories) services.Stores {
	return services.Stores{
		Tasks: r.Tasks, Repos: r.Repos, Runners: r.Runners, Jobs: r.Jobs,
		Events: r.Events, Settings: r.Settings, Linked: r.Linked, Lingering: r.Lingering,
		Routines: r.Routines, Chats: r.Chats, CI: r.CI,
	}
}

// adaptGitHub is nil for no client, which turns pushing off.
func adaptGitHub(gh GitHub) services.GitHub {
	if gh == nil {
		return nil
	}
	return githubapp.NewPort(gh)
}

// accountsPort adapts the agent accounts store to the services' port.
type accountsPort struct{ accounts JobAccounts }

var _ services.JobAccounts = accountsPort{nil}

// adaptAccounts is nil for no store, which gives jobs no MCP identity.
func adaptAccounts(accounts JobAccounts) services.JobAccounts {
	if accounts == nil {
		return nil
	}
	return accountsPort{accounts: accounts}
}

func (p accountsPort) CreateForJob(
	ctx context.Context,
	createdBy, name string,
	scope services.JobScope,
) (string, string, error) {
	account, secret, err := p.accounts.CreateForJob(ctx, createdBy, name,
		agentaccounts.Scope(scope))
	if err != nil {
		return "", "", err
	}
	return account.ClientID, secret, nil
}

func (p accountsPort) RevokeForJob(ctx context.Context, jobID uuid.UUID) error {
	return p.accounts.RevokeForJob(ctx, jobID)
}

func (p accountsPort) ActiveJobs(ctx context.Context) ([]uuid.UUID, error) {
	return p.accounts.ActiveJobs(ctx)
}

func (p accountsPort) UserForJob(
	ctx context.Context,
	jobID uuid.UUID,
) (uuid.UUID, bool, error) {
	return p.accounts.UserForJob(ctx, jobID)
}

func (p accountsPort) ScopeOf(
	ctx context.Context,
	userID uuid.UUID,
) (*services.JobScope, error) {
	scope, err := p.accounts.ScopeOf(ctx, userID)
	if err != nil || scope == nil {
		return nil, err
	}
	return &services.JobScope{JobID: scope.JobID, TaskID: scope.TaskID}, nil
}

func (p accountsPort) OwnerNames(
	ctx context.Context,
	userIDs []uuid.UUID,
) (map[uuid.UUID]string, error) {
	return p.accounts.OwnerNames(ctx, userIDs)
}
