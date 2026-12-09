package local

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"

	"tools.xdoubleu.com/wardcase/vm"
	"tools.xdoubleu.com/wardkeep/runner"
	"tools.xdoubleu.com/wardkeep/services"
	"tools.xdoubleu.com/wardkeep/sqlite"
)

// release is what the board reports as its version.
const release = services.LocalRelease

// NewServices is the board rules over the SQLite store. Slack is unset and the
// GitHub App is set from Settings (GitHubSettings); accounts, when set, are the
// jobs' board accounts.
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
	keys := NewKeychain()
	settings := NewSettings(cfg, configPath, keys, openBrowser)
	gh, err := NewGitHubSettings(svc, keys)
	if err != nil {
		logger.Error("the GitHub App is off", "error", err)
	}
	pollCtx, stopPolling := context.WithCancel(ctx)
	polled := make(chan struct{})
	go func() { defer close(polled); PollPullRequests(pollCtx, svc, logger) }()
	defer func() { stopPolling(); <-polled }()
	defer startScheduler(ctx, svc, logger)()
	jobs, err := startJobs(ctx, svc, cfg, JobOptions{
		Settings: settings, Token: "", DataDir: filepath.Dir(dbPath),
		Secrets: keys, Exec: vm.OSExecer{BinDirs: nil}, Log: logger, GitHub: gh,
	})
	if err != nil {
		return err
	}
	defer jobs()
	handler := NewHandler(HandlerDeps{
		Svc: svc, Accounts: accounts, UI: ui, Logger: logger,
		Settings: settings, GitHub: gh,
	})
	grafana := NewGrafana(keys, nil)
	monitor := &Monitor{
		Sources: []MonitoringSource{
			FactoryHealth{Svc: svc, Log: store, Now: nil},
			NewGitHubSource(svc.Repos, gh.Reader),
			SentrySource{
				Config: settings.Sentry,
				Token:  func() (string, error) { return keys.Get(secretSentry) },
				Client: SafeClient(false),
			},
			grafana,
		},
		Log: store, Logger: logger, Now: nil,
	}
	handler = WithMonitoring(monitor, logger, WithGrafana(grafana, logger, handler))
	defer startTunnel(ctx, cfg, ln.Addr().String(), handler, keys, logger)()
	return Serve(ctx, ln, handler)
}

// openBrowser shows url in the default browser with macOS's `open`.
func openBrowser(url string) error {
	return exec.CommandContext(context.Background(), "open", url).Run()
}

// startJobs pairs the app's own runner and starts its claim loop when the config's
// mode runs jobs; the returned func stops it and waits.
func startJobs(
	ctx context.Context, svc *services.Services, cfg Config, o JobOptions,
) (func(), error) {
	if mode(cfg) == runner.ModeOff {
		return func() {}, nil
	}
	token, err := ensureRunner(ctx, svc, o.Secrets)
	if err != nil {
		return nil, fmt.Errorf("pair the runner: %w", err)
	}
	o.Token = token
	jobs, err := NewJobRunner(svc, cfg, o)
	if err != nil || jobs == nil {
		return func() {}, err
	}
	logger := o.Log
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

// startTunnel connects the board to its relay when the config names one; a relay
// that cannot be reached or paired never stops the board. The returned func
// stops the tunnel and waits.
func startTunnel(
	ctx context.Context,
	cfg Config,
	host string,
	handler http.Handler,
	secrets Secrets,
	logger *slog.Logger,
) func() {
	if cfg.Relay == "" {
		return func() {}
	}
	client := &http.Client{Timeout: tunnelPollWait}
	token, err := relayToken(ctx, client, cfg, secrets)
	if err != nil {
		logger.WarnContext(ctx, "the relay is not paired", "error", err)
		return func() {}
	}
	tunnel := &Tunnel{
		Base: cfg.Relay, Token: token, Host: host, Handler: handler,
		Client: client, Logger: logger, Wait: 0,
	}
	loopCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); tunnel.Run(loopCtx) }()
	return func() { cancel(); <-done }
}
