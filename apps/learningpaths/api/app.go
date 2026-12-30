// Package learningpaths implements agent-authorable learning curricula: a
// LearningPath of ordered Modules of ordered Items a user checks off, plus a
// freeform resources list.
package learningpaths

import (
	"context"
	"embed"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tools.xdoubleu.com/apps/learningpaths/api/inbound/jobs"
	lpdb "tools.xdoubleu.com/apps/learningpaths/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/outbound/todoist"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/services"
	"tools.xdoubleu.com/kit/api/crypto"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/app"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/jobqueue"
	"tools.xdoubleu.com/platform/api/observability"
	todoclient "tools.xdoubleu.com/platform/api/todos"
)

const name = "learningpaths"

//go:embed migrations/*.sql
var embedMigrations embed.FS

type LearningPaths struct {
	app.Base
	db        postgres.DB
	services  *services.Services
	jobQueue  *jobqueue.JobQueue
	resyncJob *jobs.TodoistResyncJob
}

// New builds the app. sealer encrypts per-user Todoist tokens; books and feeds
// are the ports to those apps.
func New(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	sealer *crypto.Sealer,
	books BookLookup,
	feeds FeedItemLookup,
) *LearningPaths {
	//nolint:exhaustruct //services and jobs initialised below
	a := &LearningPaths{
		Base: app.NewBase(
			ctx,
			authService,
			logger,
			cfg,
		),
		db: db,
	}
	a.services, a.resyncJob = wireServices(
		a.Logger, authService, cfg, db, sealer, books, feeds, nil,
	)

	const amountOfWorkers = 1
	a.jobQueue = jobqueue.NewJobQueue(a.Ctx, logger, amountOfWorkers, jobQueueSize, db)
	return a
}

const jobQueueSize = 2

// wireServices builds the app's services from its storage and the other apps.
func wireServices(
	logger *slog.Logger,
	authService auth.Service,
	cfg config.Config,
	db postgres.DB,
	sealer *crypto.Sealer,
	books BookLookup,
	feeds FeedItemLookup,
	reminders services.Reminders,
) (*services.Services, *jobs.TodoistResyncJob) {
	todoistConf := todoist.OAuthConfig(
		cfg.TodoistOAuthClientID, cfg.TodoistOAuthClientSecret, cfg.APIURL,
	)
	repos := lpdb.New(db, sealer)
	if reminders == nil {
		reminders = services.NewTodosReminders(
			repos.LearningPaths,
			todoclient.NewClient(cfg.TodosAddress, cfg.LearningPathsTodosKey),
			logger,
		)
	}
	svc := services.New(
		logger,
		repos.LearningPaths,
		repos.OAuthConnections,
		authService,
		todoistConf,
		todoist.Vendor(),
		books,
		feeds,
		reminders,
	)
	var resyncJob *jobs.TodoistResyncJob
	if resyncer, ok := svc.Reminders.(interface {
		ResyncAll(context.Context) error
	}); ok {
		resyncJob = jobs.NewTodoistResyncJob(resyncer)
	}
	return svc, resyncJob
}

// pathsStore is the storage of the paths alone. Without a sealer it can't read
// the stored Todoist accounts.
func pathsStore(db postgres.DB) services.LearningPathsStore {
	return lpdb.New(db, nil).LearningPaths
}

func (a *LearningPaths) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
}

func (a *LearningPaths) Start() error {
	return a.jobQueue.AddJob(
		observability.NewTrackedJob(a.resyncJob, a.db),
		func(_ string, _ bool, _ *time.Time) {},
	)
}

// Shutdown drains background tasks, then the job queue.
func (a *LearningPaths) Shutdown(ctx context.Context) error {
	return errors.Join(a.Base.Shutdown(ctx), a.jobQueue.Wait(ctx))
}

func (a *LearningPaths) GetName() string {
	return name
}

func (a *LearningPaths) GetDisplayName() string {
	return "Learning Paths"
}

// TodoistServiceForTest exposes the Todoist service to external tests.
func (a *LearningPaths) TodoistServiceForTest() *services.TodoistService {
	return a.services.Todoist
}
