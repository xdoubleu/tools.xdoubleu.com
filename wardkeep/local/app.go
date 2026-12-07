package local

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"tools.xdoubleu.com/wardcase/vm"
	"tools.xdoubleu.com/wardkeep/runner"
	"tools.xdoubleu.com/wardkeep/services"
	"tools.xdoubleu.com/wardkeep/sqlite"
)

// release is what the board reports as its version.
const release = "local"

// NewServices is the board rules over the SQLite store. The local app has no
// GitHub App or Slack, so those ports are unset; accounts, when set, are the jobs'
// board accounts.
func NewServices(store *sqlite.Store, accounts *JobAccounts) *services.Services {
	var jobAccounts services.JobAccounts
	if accounts != nil {
		jobAccounts = accounts
	}
	return services.New(services.Stores{
		Tasks:     store.Tasks,
		Repos:     store.Repos,
		Runners:   store.Runners,
		Jobs:      store.Jobs,
		Events:    store.Events,
		Settings:  store.Settings,
		Linked:    store.Linked,
		Lingering: store.Lingering,
		Routines:  store.Routines,
		Chats:     store.Chats,
		CI:        store.CI,
	}, jobAccounts, nil, nil, "", release)
}

// Run opens the store the config names and serves the board on its loopback
// address until ctx ends. ui is the built SPA.
func Run(
	ctx context.Context,
	cfg Config,
	configPath string,
	ui fs.FS,
	out io.Writer,
) error {
	ln, err := Listen(ctx, cfg.ListenAddr())
	if err != nil {
		return err
	}
	defer func() { _ = ln.Close() }()

	dbPath := cfg.DBPath(configPath)
	if err = os.MkdirAll(filepath.Dir(dbPath), dirPerm); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	store, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		return fmt.Errorf("open %s: %w", dbPath, err)
	}
	defer func() { _ = store.Close() }()

	logger := slog.New(slog.NewTextHandler(out, nil))
	_, _ = fmt.Fprintf(out, "Wardkeep is at http://%s\n", ln.Addr())
	accounts := NewJobAccounts()
	svc := NewServices(store, accounts)
	jobs, err := startJobs(
		ctx, svc, cfg, filepath.Dir(dbPath), NewKeychain(), vm.OSExecer{BinDirs: nil}, logger)
	if err != nil {
		return err
	}
	defer jobs()
	return Serve(ctx, ln, Handler(svc, accounts, ui, logger))
}

// startJobs pairs the app's own runner and starts its claim loop when the config's
// mode runs jobs; the returned func stops it and waits.
func startJobs(
	ctx context.Context,
	svc *services.Services,
	cfg Config,
	dataDir string,
	secrets Secrets,
	exec runner.Execer,
	logger *slog.Logger,
) (func(), error) {
	if mode(cfg) == runner.ModeOff {
		return func() {}, nil
	}
	token, err := ensureRunner(ctx, svc, secrets)
	if err != nil {
		return nil, fmt.Errorf("pair the runner: %w", err)
	}
	jobs, err := NewJobRunner(
		svc, cfg, token, dataDir, secrets, exec, logger)
	if err != nil || jobs == nil {
		return func() {}, err
	}
	loopCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if loopErr := jobs.Loop(loopCtx); loopErr != nil {
			logger.Error("the job runner ended", "error", loopErr)
		}
	}()
	return func() { cancel(); <-done }, nil
}
