// Package movies implements a per-user movies & series backlog, plus one
// shared with the user's family, backed by TMDB metadata.
package movies

import (
	"context"
	"embed"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tools.xdoubleu.com/apps/movies/api/inbound/jobs"
	moviesdb "tools.xdoubleu.com/apps/movies/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/movies/api/internal/outbound/tmdb"
	"tools.xdoubleu.com/apps/movies/api/internal/services"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/app"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/jobqueue"
	"tools.xdoubleu.com/platform/api/observability"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

// Families tells which family someone is in, whose shared list they use.
type Families interface {
	EnsureFamily(ctx context.Context, userID string) (uuid.UUID, error)
}

type Movies struct {
	app.Base
	db         postgres.DB
	services   *services.Services
	jobQueue   *jobqueue.JobQueue
	refreshJob jobs.RefreshMetadataJob
}

func New(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	families Families,
) *Movies {
	return NewWithTMDB(
		ctx, authService, logger, cfg, db, families, newTMDBClient(logger, cfg),
	)
}

// NewWithTMDB builds the app around the given TMDB client; nil disables
// search and adding.
func NewWithTMDB(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	families Families,
	tmdbClient services.Catalog,
) *Movies {
	//nolint:exhaustruct //services, jobs initialised below
	a := &Movies{
		Base: app.NewBase(ctx, authService, logger, cfg),
		db:   db,
	}
	a.services = services.New(
		moviesdb.New(db).Movies, authService, tmdbClient, families,
	)

	const amountOfWorkers = 1
	const jobQueueSize = 10
	a.jobQueue = jobqueue.NewJobQueue(a.Ctx, logger, amountOfWorkers, jobQueueSize, db)
	a.refreshJob = jobs.NewRefreshMetadataJob(a.services.Movies)
	return a
}

func newTMDBClient(logger *slog.Logger, cfg config.Config) services.Catalog {
	if cfg.TMDBAPIKey == "" {
		logger.Warn("MOVIES_TMDB_API_KEY not set; movies search is disabled")
		return nil
	}
	return tmdb.New(cfg.TMDBAPIKey)
}

// Shutdown drains background tasks, then the job queue.
func (a *Movies) Shutdown(ctx context.Context) error {
	return errors.Join(a.Base.Shutdown(ctx), a.jobQueue.Wait(ctx))
}

func (a *Movies) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
}

func (a *Movies) Start() error {
	noop := func(_ string, _ bool, _ *time.Time) {}
	return a.jobQueue.AddJob(observability.NewTrackedJob(a.refreshJob, a.db), noop)
}

// RefreshNow runs the catalog refresh job once, outside its schedule.
func (a *Movies) RefreshNow(ctx context.Context) error {
	return observability.NewTrackedJob(a.refreshJob, a.db).Run(ctx, a.Logger)
}

func (a *Movies) GetName() string {
	return "movies"
}

func (a *Movies) GetDisplayName() string {
	return "Movies & Series"
}
