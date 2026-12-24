package feeds

import (
	"context"
	"embed"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tools.xdoubleu.com/apps/feeds/api/inbound/jobs"
	feedsdb "tools.xdoubleu.com/apps/feeds/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/feeds/api/internal/outbound/resend"
	"tools.xdoubleu.com/apps/feeds/api/internal/services"
	"tools.xdoubleu.com/internal/app"
	"tools.xdoubleu.com/internal/config"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/kit/webfetch"
	"tools.xdoubleu.com/internal/platform/account"
	"tools.xdoubleu.com/internal/platform/auth"
	"tools.xdoubleu.com/internal/platform/jobqueue"
	"tools.xdoubleu.com/internal/platform/notifications"
	"tools.xdoubleu.com/internal/platform/observability"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

// userAgent identifies the feeds app's web fetches to origin servers.
const userAgent = "tools.xdoubleu.com feeds bot"

// SetResendAPIBaseURL overrides the Resend API base URL. Tests only.
func SetResendAPIBaseURL(u string) { resend.SetBaseURL(u) }

type Feeds struct {
	app.Base
	db postgres.DB
	// Services is exported so integration tests can seed through it.
	Services    *services.Services
	jobQueue    *jobqueue.JobQueue
	feedPollJob *jobs.FeedPollJob
	expiryJob   *jobs.FeedExpiryJob
	dailyJob    *jobs.DailyEmailJob
}

func New(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	notifications *notifications.Service,
	appUsersRepo *account.AppUsersRepository,
) *Feeds {
	return NewInner(
		ctx,
		authService,
		logger,
		cfg,
		db,
		webfetch.New(logger, userAgent, cfg.Env != config.ProdEnv),
		notifications,
		appUsersRepo,
	)
}

// NewInner allows tests to inject a fake webfetch.Client.
func NewInner(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	webFetchClient webfetch.Client,
	notifications *notifications.Service,
	appUsersRepo *account.AppUsersRepository,
) *Feeds {
	//nolint:exhaustruct // jobQueue/Services/feedPollJob initialised below
	a := &Feeds{
		Base: app.NewBase(ctx, authService, logger, cfg),
		db:   db,
	}

	const amountOfWorkers = 1
	const jobQueueSize = 10
	a.jobQueue = jobqueue.NewJobQueue(
		a.Ctx,
		logger,
		amountOfWorkers,
		jobQueueSize,
		a.db,
	)

	repos := feedsdb.New(db)
	a.Services = services.New(
		logger,
		a.Background,
		services.Stores{
			Feeds:       repos.Feeds,
			Items:       repos.Items,
			FilterRules: repos.FilterRules,
			Email:       repos.Email,
		},
		webFetchClient,
		cfg.EmailInboundDomain,
		authService,
		notifications,
		appUsersRepo,
		cfg.WebURL,
		resend.New(cfg.ResendAPIKey),
	)
	a.feedPollJob = jobs.NewFeedPollJob(a.Services.Feeds)
	a.expiryJob = jobs.NewFeedExpiryJob(a.Services.Feeds)
	a.dailyJob = jobs.NewDailyEmailJob(a.Services.Email)

	return a
}

func (a *Feeds) Start() error {
	noop := func(_ string, _ bool, _ *time.Time) {}
	if err := a.jobQueue.AddJob(
		observability.NewTrackedJob(a.feedPollJob, a.db),
		noop,
	); err != nil {
		return err
	}
	if err := a.jobQueue.AddJob(
		observability.NewTrackedJob(a.expiryJob, a.db),
		noop,
	); err != nil {
		return err
	}
	return a.jobQueue.AddJob(
		observability.NewTrackedJob(a.dailyJob, a.db),
		noop,
	)
}

// Shutdown drains background tasks, then the job queue.
func (a *Feeds) Shutdown(ctx context.Context) error {
	return errors.Join(a.Base.Shutdown(ctx), a.jobQueue.Wait(ctx))
}

func (a *Feeds) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
}

// RunPollNow runs the poll synchronously as a TrackedJob, so it shows up in
// global.job_runs.
func (a *Feeds) RunPollNow(ctx context.Context) error {
	return observability.NewTrackedJob(a.feedPollJob, a.db).Run(ctx, a.Logger)
}

// RunExpiryNow runs the expiry synchronously as a TrackedJob.
func (a *Feeds) RunExpiryNow(ctx context.Context) error {
	return observability.NewTrackedJob(a.expiryJob, a.db).Run(ctx, a.Logger)
}

// RunDailyEmailNow runs the daily email job synchronously as a TrackedJob.
func (a *Feeds) RunDailyEmailNow(ctx context.Context) error {
	return observability.NewTrackedJob(a.dailyJob, a.db).Run(ctx, a.Logger)
}

func (a *Feeds) GetName() string {
	return "feeds"
}

func (a *Feeds) GetDisplayName() string {
	return "Feeds"
}
