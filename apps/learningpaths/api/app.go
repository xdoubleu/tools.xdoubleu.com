// Package learningpaths implements agent-authorable learning curricula: a
// LearningPath of ordered Modules of ordered Items a user checks off, plus a
// freeform resources list.
package learningpaths

import (
	"context"
	"embed"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	lpdb "tools.xdoubleu.com/apps/learningpaths/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/services"
	"tools.xdoubleu.com/common/api/app"
	"tools.xdoubleu.com/common/api/auth"
	todoclient "tools.xdoubleu.com/common/api/clients/todos"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

const name = "learningpaths"

//go:embed migrations/*.sql
var embedMigrations embed.FS

type LearningPaths struct {
	app.Base
	db       postgres.DB
	services *services.Services
}

// New builds the app. books and feeds are the ports to those apps.
func New(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	books BookLookup,
	feeds FeedItemLookup,
) *LearningPaths {
	//nolint:exhaustruct //services initialised below
	a := &LearningPaths{
		Base: app.NewBase(
			ctx,
			authService,
			logger,
			cfg,
		),
		db: db,
	}
	a.services = wireServices(a.Logger, authService, cfg, db, books, feeds, nil)
	return a
}

// wireServices builds the app's services from its storage and the other apps.
func wireServices(
	logger *slog.Logger,
	authService auth.Service,
	cfg config.Config,
	db postgres.DB,
	books BookLookup,
	feeds FeedItemLookup,
	reminders services.Reminders,
) *services.Services {
	repos := lpdb.New(db)
	if reminders == nil {
		reminders = services.NewTodosReminders(
			repos.LearningPaths,
			todoclient.NewClient(cfg.TodosAddress, cfg.LearningPathsTodosKey),
			logger,
		)
	}
	return services.New(
		logger,
		repos.LearningPaths,
		authService,
		books,
		feeds,
		reminders,
	)
}

// pathsStore is the storage of the paths alone.
func pathsStore(db postgres.DB) services.LearningPathsStore {
	return lpdb.New(db).LearningPaths
}

func (a *LearningPaths) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
}

func (a *LearningPaths) Start() error {
	return nil
}

// Shutdown drains background tasks.
func (a *LearningPaths) Shutdown(ctx context.Context) error {
	return a.Base.Shutdown(ctx)
}

func (a *LearningPaths) GetName() string {
	return name
}

func (a *LearningPaths) GetDisplayName() string {
	return "Learning Paths"
}
