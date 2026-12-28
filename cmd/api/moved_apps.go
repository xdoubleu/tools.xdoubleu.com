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

// todosDBMaxConns is enough for the tools of a few people.
const todosDBMaxConns = 3

// newMovedTodos keeps Todos' tools here, working in Todos' own database. People go
// by their Pocket ID account there.
func newMovedTodos(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
) movedApp {
	todosDB := db
	if cfg.TodosDBDsn != "" && !cfg.IsWorkers() {
		pool, err := newDBPool(logger, cfg.TodosDBDsn, todosDBMaxConns)
		if err != nil {
			panic(err)
		}
		todosDB = postgres.NewSpanDB(pool)
	}
	app := todos.New(ctx, authService, logger, cfg, todosDB)
	links := pocketidadapters.NewLinks(db)
	account := func(ctx context.Context, userID string) (string, error) {
		subject, err := links.SubjectOf(ctx, userID)
		if errors.Is(err, pocketid.ErrNotLinked) {
			return "", connect.Errorf(connect.CodeFailedPrecondition,
				"link your account to Pocket ID first, in the settings")
		}
		return subject, err
	}
	return movedApp{
		App: app, MCPToolProvider: app.ToolsFor(account),
		migrate: cfg.TodosDBDsn == "",
	}
}
