package local

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"tools.xdoubleu.com/wardkeep/services"
	"tools.xdoubleu.com/wardkeep/sqlite"
)

// release is what the board reports as its version.
const release = "local"

// NewServices is the board rules over the SQLite store. The local app has no
// GitHub App, Slack or agent accounts yet, so those ports are unset.
func NewServices(store *sqlite.Store) *services.Services {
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
	}, nil, nil, nil, "", release)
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
	return Serve(ctx, ln, Handler(NewServices(store), ui, logger))
}
