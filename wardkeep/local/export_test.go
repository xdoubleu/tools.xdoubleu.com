package local

import (
	"context"
	"log/slog"
	"time"

	"tools.xdoubleu.com/wardkeep/boardmcp"
	"tools.xdoubleu.com/wardkeep/runner"
	"tools.xdoubleu.com/wardkeep/services"
)

// NewTestKeychain is a Keychain over a fake `security`.
func NewTestKeychain(run func(args ...string) ([]byte, int, error)) *Keychain {
	return &Keychain{run: run}
}

// RunSecurity runs the real `security` command.
func RunSecurity(args ...string) ([]byte, int, error) { return runSecurity(args...) }

// EnsureRunner exposes ensureRunner.
func EnsureRunner(
	ctx context.Context, svc *services.Services, secrets Secrets,
) (string, error) {
	return ensureRunner(ctx, svc, secrets)
}

// StartJobs exposes startJobs.
func StartJobs(
	ctx context.Context,
	svc *services.Services,
	cfg Config,
	dataDir string,
	secrets Secrets,
	exec runner.Execer,
	logger *slog.Logger,
) (func(), error) {
	return startJobs(ctx, svc, cfg, dataDir, secrets, exec, logger)
}

// SetClock replaces the accounts' clock.
func (a *JobAccounts) SetClock(now func() time.Time) { a.now = now }

// MCPPresenter is the presenter of the job tools' results.
func MCPPresenter(svc *services.Services) boardmcp.Presenter {
	return mcpPresenter{p: presenter{labels: svc.Jobs}}
}
