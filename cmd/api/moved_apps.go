package main

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	todos "tools.xdoubleu.com/apps/todos/api"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/identity/pocketid"
	pocketidadapters "tools.xdoubleu.com/platform/api/identity/pocketid/adapters"
)

// movedApp has a program, an address and a database of its own (cmd/<app>). Here
// are only its tools for programs such as Claude, until those move as well.
type movedApp struct {
	App
	MCPToolProvider

	// migrate is for a computer where the tools use this server's database.
	migrate bool
}

// Routes adds nothing: spa.Config.Moved leads visitors to the new address.
func (movedApp) Routes(string, *gate.Router) {}

// ApplyMigrations leaves the app's own database to the app.
func (a movedApp) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	if !a.migrate {
		return nil
	}
	return a.App.ApplyMigrations(ctx, db)
}

// Start starts none of the app's jobs: its own program runs them.
func (movedApp) Start() error { return nil }

// ownDBMaxConns is enough for the tools of a few people.
const ownDBMaxConns = 3

// ownDB is a moved app's own database, or this server's without a dsn.
func ownDB(logger *slog.Logger, dsn string, db postgres.DB) postgres.DB {
	if dsn == "" {
		return db
	}
	pool, err := newDBPool(logger, dsn, ownDBMaxConns)
	if err != nil {
		panic(err)
	}
	return postgres.NewSpanDB(pool)
}

// accountIn says who a user is in a moved app, where people go by their Pocket ID
// account.
func accountIn(db postgres.DB) func(context.Context, string) (string, error) {
	links := pocketidadapters.NewLinks(db)
	return func(ctx context.Context, userID string) (string, error) {
		subject, err := links.SubjectOf(ctx, userID)
		if errors.Is(err, pocketid.ErrNotLinked) {
			return "", errNotLinked
		}
		return subject, err
	}
}

//nolint:gochecknoglobals // an error to compare with
var errNotLinked = connect.Errorf(connect.CodeFailedPrecondition,
	"link your account to Pocket ID first, in the settings")

// newMovedTodos keeps Todos' tools here, working in Todos' own database.
func newMovedTodos(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
) movedApp {
	dsn := cfg.TodosDBDsn
	if cfg.IsWorkers() {
		dsn = ""
	}
	app := todos.New(ctx, authService, logger, cfg, ownDB(logger, dsn, db))
	return movedApp{
		App: app, MCPToolProvider: app.ToolsFor(accountIn(db)),
		migrate: cfg.TodosDBDsn == "",
	}
}
