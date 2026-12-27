package main

import (
	"context"
	"embed"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"
	_ "time/tzdata"

	"github.com/getsentry/sentry-go"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	factory "tools.xdoubleu.com/apps/factory/api"
	feeds "tools.xdoubleu.com/apps/feeds/api"
	"tools.xdoubleu.com/kit/api/crypto"
	"tools.xdoubleu.com/kit/api/database/postgres"
	essentialogger "tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/kit/api/sentrytools"
	"tools.xdoubleu.com/platform/api/account"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/communication/httptools"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/connectflow"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/family"
	"tools.xdoubleu.com/platform/api/github"
	"tools.xdoubleu.com/platform/api/home"
	"tools.xdoubleu.com/platform/api/identity/oauth2as"
	"tools.xdoubleu.com/platform/api/identity/pocketid"
	pocketidadapters "tools.xdoubleu.com/platform/api/identity/pocketid/adapters"
	"tools.xdoubleu.com/platform/api/jobqueue"
	"tools.xdoubleu.com/platform/api/mailer"
	"tools.xdoubleu.com/platform/api/notifications"
	"tools.xdoubleu.com/platform/api/oauthconn"
	"tools.xdoubleu.com/platform/api/obs"
	"tools.xdoubleu.com/platform/api/observability"
	"tools.xdoubleu.com/platform/api/observability/jobs"
	"tools.xdoubleu.com/platform/api/reposignals"
	platformrepositories "tools.xdoubleu.com/platform/api/repositories"
	"tools.xdoubleu.com/platform/api/sentryapi"
)

//go:embed migrations/*.sql
var globalMigrations embed.FS

// storageScanRunner is the slice of *books.Books TriggerStorageScan needs.
type storageScanRunner interface {
	StartStorageScan()
}

// unhealthyFeedLister is the slice of *feeds.Feeds GetUnhealthyFeeds needs.
// Unlike jobs.unhealthyFeedLister, it returns feeds.UnhealthyFeed directly.
type unhealthyFeedLister interface {
	ListUnhealthy(ctx context.Context) ([]feeds.UnhealthyFeed, error)
}

type Application struct {
	ctx                           context.Context
	logger                        *slog.Logger
	config                        config.Config
	db                            *pgxpool.Pool
	auth                          *auth.LocalService
	authSealer                    *crypto.Sealer
	oauth2as                      *oauth2as.Wiring
	oauthConnect                  *connectflow.ConnectFlow
	pocketID                      *pocketid.Flow
	family                        family.Service
	platform                      *Platform
	apps                          *Apps
	disabledApps                  DisabledApps
	booksApp                      storageScanRunner
	jobTokens                     *jobTokens
	feedsApp                      unhealthyFeedLister
	homeSources                   home.Sources
	appUsersRepo                  *account.AppUsersRepository
	usage                         *observability.UsageRecorder
	notifications                 *notifications.Service
	jobRunsRepo                   *platformrepositories.JobRunsRepository
	usageRepo                     *platformrepositories.UsageRepository
	storageRepo                   *platformrepositories.StorageSnapshotsRepository
	dbStatsRepo                   *platformrepositories.DBStatsRepository
	logsRepo                      *platformrepositories.LogsRepository
	notificationSettingsRepo      *platformrepositories.NotificationSettingsRepository
	githubClient                  github.Client
	sentryClient                  sentryapi.Client
	oauthConnRepo                 *oauthconn.OAuthConnectionsRepository
	oauthState                    *oauthconn.StateStore
	issueSignalCollectorJob       *jobs.IssueSignalCollectorJob
	repoSignals                   reposignals.Source
	transactionLatencyRepo        *platformrepositories.TransactionLatencyRepository
	transactionLatencySnapshotJob *jobs.TransactionLatencySnapshotJob
	weeklyDigestJob               *jobs.WeeklyDigestJob
	logPruneJob                   *jobs.LogPruneJob
	loginFailurePruneJob          *auth.LoginFailurePruneJob
	globalJobQueue                *jobqueue.JobQueue
}

// accountDeps builds the account module's Deps from the wiring Application
// already holds.
func (app *Application) accountDeps() *account.Deps {
	return &account.Deps{
		Auth:     app.auth,
		Config:   app.config,
		AppUsers: app.appUsersRepo,
		Family:   app.family,
		PocketID: app.accountPocketID(),
	}
}

// pocketIDFlow is nil when no Pocket ID is configured. It also makes sign-ins
// keep asking Pocket ID.
func (app *Application) pocketIDFlow() *pocketid.Flow {
	if app.config.PocketIDIssuer == "" {
		return nil
	}
	provider := app.pocketIDProvider()
	watch := pocketid.NewWatch(
		provider,
		pocketidadapters.NewGrants(app.db, app.authSealer),
		pocketid.NewGroupAccess(
			app.appUsersRepo, app.appNames, app.auth.InvalidateUserCache,
		),
		app.logger,
	)
	app.auth.People = watch
	return pocketid.NewFlow(
		provider,
		pocketidadapters.NewLinks(app.db),
		app.auth,
		watch,
		app.config.WebURL,
		app.config.Env == config.ProdEnv,
		app.logger,
	)
}

func (app *Application) pocketIDProvider() *pocketidadapters.Provider {
	return pocketidadapters.NewProvider(
		app.config.PocketIDIssuer,
		app.config.PocketIDClientID,
		app.config.APIURL+pocketid.CallbackPath,
	)
}

func (app *Application) appNames() []string {
	services := app.services()
	names := make([]string, 0, len(services))
	for _, a := range services {
		names = append(names, a.GetName())
	}
	return names
}

func (app *Application) accountPocketID() *account.PocketID {
	if app.pocketID == nil {
		return nil
	}
	return &account.PocketID{
		Flow:  app.pocketID,
		Links: pocketidadapters.NewLinks(app.db),
	}
}

// obsDeps builds the observability module's Deps from the wiring Application
// already holds. booksApp is set after construction, so this is a method, not
// a struct field.
func (app *Application) obsDeps() *obs.Deps {
	return &obs.Deps{
		Logger:                   app.logger,
		Config:                   app.config,
		AppUsersRepo:             app.appUsersRepo,
		JobRunsRepo:              app.jobRunsRepo,
		UsageRepo:                app.usageRepo,
		StorageRepo:              app.storageRepo,
		DBStatsRepo:              app.dbStatsRepo,
		LogsRepo:                 app.logsRepo,
		NotificationSettingsRepo: app.notificationSettingsRepo,
		OAuthConnRepo:            app.oauthConnRepo,
		TransactionLatencyRepo:   app.transactionLatencyRepo,
		OAuthState:               app.oauthState,
		GithubClient:             app.githubClient,
		SentryClient:             app.sentryClient,
		Repos:                    app.repoSignals,
		StorageScan:              app.booksApp,
		AppNames:                 app.appNames(),
	}
}

//	@title			tools
//	@version		1.0
//	@license.name	GPL-3.0
//	@Accept			json
//	@Produce		json

const (
	dbMaxIdleTime        = "15m"
	dbConnectTimeoutSecs = 10
	dbRetrySleep         = 2 * time.Second
	dbMaxRetryDuration   = 20 * time.Second
	httpReadTimeout      = 5 * time.Second
	httpWriteTimeout     = 10 * time.Second
	// migrationLockKey is the advisory lock serializing migrations across
	// replicas.
	migrationLockKey = 20260101
	// usageFlushInterval is how often request counts go to global.usage_daily.
	usageFlushInterval = time.Minute
	// globalJobQueueWorkers/globalJobQueueSize size the cross-app job queue.
	globalJobQueueWorkers = 1
	globalJobQueueSize    = 10
	// The heap watchdog thresholds sit below each role's container cap
	// (config/deploy.api.yml) so it logs before the kill; the workers cap is
	// above the memory-heavy books jobs' peak. See observability.WatchHeap.
	webHeapWatchThreshold     = 400 << 20
	workersHeapWatchThreshold = 1200 << 20
	heapWatchInterval         = 5 * time.Second
	logFlushTimeout           = 5 * time.Second
)

// migrationLockTimeout makes a replica fail loudly if a stale connection
// holds the migration lock. A var so tests can shrink it.
//
//nolint:gochecknoglobals //test seam, see comment above
var migrationLockTimeout = 20 * time.Second

// newDBPool opens the shared pgx pool; tests reuse it.
func newDBPool(
	logger *slog.Logger,
	dsn string,
	maxConns int,
) (*pgxpool.Pool, error) {
	return postgres.Connect(
		logger, dsn, maxConns, dbMaxIdleTime,
		dbConnectTimeoutSecs, dbRetrySleep, dbMaxRetryDuration,
	)
}

func main() {
	ctx, stop := newRootContext()
	defer stop()

	cfg := config.New(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	bootLogger := slog.New(sentrytools.NewLogHandler(cfg.Env,
		slog.NewTextHandler(os.Stdout, nil)))
	db, err := newDBPool(bootLogger, cfg.DBDsn, cfg.DBMaxConns)
	if err != nil {
		panic(err)
	}
	defer db.Close()

	// Built after the DB pool, which the log-teeing handler needs.
	logHandler := observability.NewLogRepoHandler(
		sentrytools.NewLogHandler(cfg.Env, slog.NewTextHandler(os.Stdout, nil)),
		platformrepositories.NewLogsRepository(db),
	)
	// Deferred after db.Close, so it flushes first.
	defer flushLogs(logHandler)
	logger := slog.New(logHandler)
	// Route slog.Default() through the same chain.
	slog.SetDefault(logger)

	app := NewApplication(ctx, logger, cfg, db)

	go observability.WatchHeap(
		ctx, logger, heapWatchThreshold(cfg.Role), heapWatchInterval,
	)

	handler, err := app.Handler()
	if err != nil {
		panic(err)
	}

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Port),
		Handler:      handler,
		IdleTimeout:  time.Minute,
		ReadTimeout:  httpReadTimeout,
		WriteTimeout: httpWriteTimeout,
	}
	err = httptools.Serve(ctx, logger, srv, cfg.Env, httpShutdownTimeout)
	if err != nil {
		logger.Error("failed to serve server", essentialogger.ErrAttr(err))
	}

	// Drain background tasks, job pools, email and usage counts here; the
	// deferred log flush and db.Close then run, in that order. The flush stays
	// deferred so a panicking boot still writes its logs.
	stop()
	if err = app.Shutdown(context.Background()); err != nil {
		logger.ErrorContext(app.ctx, "shutdown did not drain cleanly",
			essentialogger.ErrAttr(err))
	}
	sentry.Flush(sentryFlushTimeout)
}

// flushLogs writes the log records still queued for global.log_entries.
func flushLogs(logHandler *observability.LogRepoHandler) {
	ctx, cancel := context.WithTimeout(context.Background(), logFlushTimeout)
	defer cancel()
	_ = logHandler.Close(ctx)
}

func heapWatchThreshold(role string) uint64 {
	if role == config.RoleWorkers {
		return workersHeapWatchThreshold
	}
	return webHeapWatchThreshold
}

// handler is the full API for the web role; the workers role serves only
// /health and /metrics, which Prometheus scrapes by the shared service label.
func (app *Application) handler() http.Handler {
	if !app.config.IsWorkers() {
		return app.Routes()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+healthPath, app.healthHandler)
	mux.Handle(
		"GET "+observability.MetricsPath,
		observability.MetricsHandler(app.config.ObservabilityIngestSecret),
	)
	return mux
}

// newOAuthSealer builds the AES-GCM sealer for OAuth tokens and TOTP secrets.
// Returns nil without ENCRYPTION_KEY; those features are then unavailable.
func newOAuthSealer(logger *slog.Logger, config config.Config) *crypto.Sealer {
	if config.EncryptionKey == "" {
		logger.Warn(
			"ENCRYPTION_KEY not set — GitHub/Sentry OAuth connections and " +
				"TOTP enrollment cannot be stored",
		)
		return nil
	}
	sealer, err := crypto.New(config.EncryptionKey)
	if err != nil {
		panic(err)
	}
	return sealer
}

// newNotificationsService builds the shared Resend-backed notifications outbox,
// so mail never blocks a request and survives a restart.
func newNotificationsService(
	ctx context.Context,
	logger *slog.Logger,
	config config.Config,
	db *pgxpool.Pool,
) *notifications.Service {
	mailClient := mailer.New(
		config.ResendAPIKey,
		config.EmailFrom,
		config.NotifyEmailTo,
	)
	return notifications.NewDurable(
		ctx,
		logger,
		mailClient,
		platformrepositories.NewNotificationOutboxRepository(db),
	)
}

// newObservabilityClients builds the external observability clients, each
// resolving its token from oauthConnRepo.
func newObservabilityClients(
	logger *slog.Logger,
	config config.Config,
	oauthConnRepo *oauthconn.OAuthConnectionsRepository,
) (github.Client, sentryapi.Client) {
	if config.GithubOAuthClientID == "" || config.GithubOAuthClientSecret == "" {
		logger.Warn(
			"GITHUB_OAUTH_CLIENT_ID/SECRET not set — GitHub OAuth connect will fail",
		)
	}
	githubClient := github.New(
		logger,
		oauthconn.NewTokenFunc(
			oauthConnRepo, domain.OAuthProviderGithub,
			github.OAuthConfig(
				config.GithubOAuthClientID, config.GithubOAuthClientSecret,
				config.APIURL,
			),
		),
		oauthConnRepo,
	)
	if config.SentryOAuthClientID == "" || config.SentryOAuthClientSecret == "" {
		logger.Warn(
			"SENTRY_OAUTH_CLIENT_ID/SECRET not set — Sentry OAuth connect will fail",
		)
	}
	sentryClient := sentryapi.New(
		logger,
		oauthconn.NewTokenFunc(
			oauthConnRepo, domain.OAuthProviderSentry,
			sentryapi.OAuthConfig(
				config.SentryOAuthClientID, config.SentryOAuthClientSecret,
				config.APIURL,
			),
		),
		oauthConnRepo,
	)
	return githubClient, sentryClient
}

// newCrossAppJobs builds the jobs on globalJobQueue. transactionLatencyRepo is
// returned too, since handlers read it directly.
func newCrossAppJobs(
	db *pgxpool.Pool,
	sentryClient sentryapi.Client,
	githubClient github.Client,
	storageSnapshotsRepo *platformrepositories.StorageSnapshotsRepository,
	dbStatsRepo *platformrepositories.DBStatsRepository,
) (
	*jobs.IssueSignalCollectorJob,
	*platformrepositories.TransactionLatencyRepository,
	*jobs.TransactionLatencySnapshotJob,
) {
	transactionLatencyRepo := platformrepositories.NewTransactionLatencyRepository(db)

	issueSignalCollectorJob := jobs.NewIssueSignalCollectorJob(
		githubClient, sentryClient, storageSnapshotsRepo, dbStatsRepo,
		transactionLatencyRepo,
	)

	transactionLatencySnapshotJob := jobs.NewTransactionLatencySnapshotJob(
		sentryClient, transactionLatencyRepo,
	)

	return issueSignalCollectorJob, transactionLatencyRepo,
		transactionLatencySnapshotJob
}

// feedsHealthAdapter bridges feeds.UnhealthyFeed to jobs.UnhealthyFeed so the
// jobs package never imports apps/feeds.
type feedsHealthAdapter struct {
	feeds *feeds.Feeds
}

func (a feedsHealthAdapter) ListUnhealthy(
	ctx context.Context,
) ([]jobs.UnhealthyFeed, error) {
	unhealthy, err := a.feeds.ListUnhealthy(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]jobs.UnhealthyFeed, len(unhealthy))
	for i, feed := range unhealthy {
		out[i] = jobs.UnhealthyFeed{
			Title:               feed.Title,
			URL:                 feed.URL,
			LastError:           feed.LastError,
			ConsecutiveFailures: feed.ConsecutiveFailures,
		}
	}
	return out, nil
}

// feedsDigestAdapter bridges *feeds.Feeds to jobs.feedDigestItemsLister.
type feedsDigestAdapter struct {
	feeds *feeds.Feeds
}

func (a feedsDigestAdapter) ListDigestItems(
	ctx context.Context,
) (jobs.FeedDigestItems, error) {
	items, err := a.feeds.ListDigestItems(ctx)
	if err != nil {
		return jobs.FeedDigestItems{}, err
	}
	convert := func(in []feeds.DigestItem) []jobs.FeedDigestItem {
		out := make([]jobs.FeedDigestItem, len(in))
		for i, d := range in {
			out[i] = jobs.FeedDigestItem(d)
		}
		return out
	}
	return jobs.FeedDigestItems{
		Newest:     convert(items.Newest),
		LastChance: convert(items.LastChance),
	}, nil
}

func newWeeklyDigestJob(
	feedsApp *feeds.Feeds,
	notificationsSvc *notifications.Service,
	notificationSettingsRepo *platformrepositories.NotificationSettingsRepository,
) *jobs.WeeklyDigestJob {
	return jobs.NewWeeklyDigestJob(
		feedsHealthAdapter{feeds: feedsApp},
		feedsDigestAdapter{feeds: feedsApp},
		notificationsSvc,
		notificationSettingsRepo,
	)
}

// startCrossAppJobs registers the jobs on app.globalJobQueue.
func startCrossAppJobs(app *Application) error {
	noopCallback := func(_ string, _ bool, _ *time.Time) {}
	if err := app.globalJobQueue.AddJob(
		observability.NewTrackedJob(app.issueSignalCollectorJob, app.db), noopCallback,
	); err != nil {
		return err
	}
	if err := app.globalJobQueue.AddJob(
		observability.NewTrackedJob(app.transactionLatencySnapshotJob, app.db),
		noopCallback,
	); err != nil {
		return err
	}
	if err := app.globalJobQueue.AddJob(
		observability.NewTrackedJob(app.weeklyDigestJob, app.db), noopCallback,
	); err != nil {
		return err
	}
	if err := app.globalJobQueue.AddJob(
		observability.NewTrackedJob(app.logPruneJob, app.db), noopCallback,
	); err != nil {
		return err
	}
	if err := app.globalJobQueue.AddJob(
		observability.NewTrackedJob(app.loginFailurePruneJob, app.db), noopCallback,
	); err != nil {
		return err
	}
	return app.globalJobQueue.AddJob(
		observability.NewTrackedJob(app.notifications, app.db), noopCallback,
	)
}

//nolint:funlen //composition root: wiring every dependency, not complex logic
func NewApplication(
	ctx context.Context,
	logger *slog.Logger,
	config config.Config,
	db *pgxpool.Pool,
) *Application {
	sentryHub, err := sentrytools.Init(config.Env, sentry.ClientOptions{
		Dsn:                   config.SentryDsn,
		Environment:           config.Env,
		Release:               config.Release,
		EnableTracing:         true,
		TracesSampleRate:      config.SampleRate,
		SampleRate:            config.SampleRate,
		BeforeSend:            observability.ScrubSentryEvent,
		BeforeSendTransaction: observability.ScrubSentryEvent,
	})
	if err != nil {
		panic(err)
	}
	if sentryHub != nil {
		ctx = sentry.SetHubOnContext(ctx, sentryHub)
	}

	appUsersRepo := account.NewAppUsersRepository(db)
	familyRepo := family.NewFamilyRepository(db)
	authSealer := newOAuthSealer(logger, config)
	authRepo := auth.NewRepository(db)
	authMailer := mailer.New(
		config.ResendAPIKey,
		config.EmailFrom,
		config.NotifyEmailTo,
	)
	authSvc := auth.NewService(config, authRepo, appUsersRepo, authSealer, authMailer)
	authSvc.SignInRenderer = func(
		w http.ResponseWriter, _ *http.Request, _ string,
	) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}

	notificationsSvc := newNotificationsService(ctx, logger, config, db)
	familySvc := family.New(
		familyRepo,
		authSvc,
		notificationsSvc,
		config.WebURL,
		logger,
	)

	oauthConnRepo := oauthconn.NewOAuthConnectionsRepository(db, authSealer)
	githubClient, sentryClient := newObservabilityClients(
		logger, config, oauthConnRepo,
	)

	notificationSettingsRepo := platformrepositories.NewNotificationSettingsRepository(db)
	storageSnapshotsRepo := platformrepositories.NewStorageSnapshotsRepository(db)
	dbStatsRepo := platformrepositories.NewDBStatsRepository(db)
	issueSignalCollectorJob, transactionLatencyRepo,
		transactionLatencySnapshotJob := newCrossAppJobs(
		db,
		sentryClient,
		githubClient,
		storageSnapshotsRepo,
		dbStatsRepo,
	)

	repoSignals := factory.NewRepoSignals(db)
	issueSignalCollectorJob.WithRepos(repoSignals)

	logsRepo := platformrepositories.NewLogsRepository(db)
	oauthState := oauthconn.NewStateStore()

	//nolint:exhaustruct //apps/booksApp are set after construction, see below
	app := &Application{
		ctx:        ctx,
		logger:     logger,
		config:     config,
		db:         db,
		auth:       authSvc,
		authSealer: authSealer,
		// wired below, after migrations create the auth schema
		oauth2as:                 nil,
		family:                   familySvc,
		appUsersRepo:             appUsersRepo,
		usage:                    observability.NewUsageRecorder(logger, db),
		notifications:            notificationsSvc,
		jobRunsRepo:              platformrepositories.NewJobRunsRepository(db),
		usageRepo:                platformrepositories.NewUsageRepository(db),
		storageRepo:              storageSnapshotsRepo,
		dbStatsRepo:              dbStatsRepo,
		logsRepo:                 logsRepo,
		notificationSettingsRepo: notificationSettingsRepo,
		oauthConnRepo:            oauthConnRepo,
		oauthState:               oauthState,
		oauthConnect: connectflow.NewConnectFlow(
			config, authSvc, oauthState, oauthConnRepo, logger,
		),
		githubClient:                  githubClient,
		sentryClient:                  sentryClient,
		issueSignalCollectorJob:       issueSignalCollectorJob,
		repoSignals:                   repoSignals,
		transactionLatencyRepo:        transactionLatencyRepo,
		transactionLatencySnapshotJob: transactionLatencySnapshotJob,
		globalJobQueue: jobqueue.NewJobQueue(
			ctx, logger, globalJobQueueWorkers, globalJobQueueSize, db,
		),
	}

	app.pocketID = app.pocketIDFlow()

	oidcKey := oauth2as.LoadOIDCKeyOrDegrade(logger, config.OAuthOIDCPrivateKey)
	app.jobTokens = newJobTokens(oidcKey, config)

	// One tracing wrapper for every app's queries; migrations keep the raw pool.
	spanDB := postgres.NewSpanDB(db)
	var feedsApp *feeds.Feeds
	var homeSources home.Sources
	app.platform, app.apps, app.booksApp, feedsApp, homeSources = NewApps(
		ctx, app.auth, logger, config, spanDB, notificationsSvc, appUsersRepo,
		familyRepo, authSealer, sentryClient, app.jobTokens,
	)
	app.feedsApp = feedsApp
	app.homeSources = homeSources
	app.weeklyDigestJob = newWeeklyDigestJob(
		feedsApp, notificationsSvc, notificationSettingsRepo,
	)
	app.logPruneJob = jobs.NewLogPruneJob(logsRepo)
	app.loginFailurePruneJob = auth.NewLoginFailurePruneJob(authRepo)

	err = app.ApplyMigrations(db)
	if err != nil {
		panic(err)
	}
	app.reportDisabledApps()

	oauth2Store := oauth2as.NewStore(spanDB)
	oauth2Provider := oauth2as.NewProvider(oauth2as.Config{
		HMACSecret: config.OAuthHMACSecret,
		Issuer:     config.AuthIssuer,
		APIURL:     config.APIURL,
		WebURL:     config.WebURL,
	}, oauth2Store, oidcKey)
	app.oauth2as = &oauth2as.Wiring{
		Store: oauth2Store, Provider: oauth2Provider, OIDCKey: oidcKey,
	}
	app.auth.OAuth2TokenResolver = oauth2as.NewTokenResolver(oauth2Provider)

	if err = oauth2as.EnsureRoutinesClientSecret(
		ctx, spanDB, config.OAuthRoutinesClientSecret, logger,
	); err != nil {
		panic(err)
	}

	if !config.IsWorkers() {
		// Flush request counts for the process lifetime.
		app.usage.Start(ctx, usageFlushInterval)

		if err = startCrossAppJobs(app); err != nil {
			panic(err)
		}
	}

	err = app.platform.Start(config.Role)
	if err == nil {
		err = app.apps.Without(app.disabledApps).Start(config.Role)
	}
	if err != nil {
		panic(err)
	}

	return app
}

func (app *Application) ApplyMigrations(db *pgxpool.Pool) error {
	// Session-level advisory lock on a dedicated connection so replicas never
	// migrate concurrently.
	lockConn, err := db.Acquire(app.ctx)
	if err != nil {
		return err
	}
	defer lockConn.Release()

	lockCtx, cancel := context.WithTimeout(app.ctx, migrationLockTimeout)
	defer cancel()

	app.logger.Info("acquiring migration lock")
	if _, err = lockConn.Exec(
		lockCtx, "SELECT pg_advisory_lock($1)", migrationLockKey,
	); err != nil {
		return fmt.Errorf("failed to acquire migration lock: %w", err)
	}
	app.logger.Info("acquired migration lock")
	defer func() {
		_, _ = lockConn.Exec(
			app.ctx, "SELECT pg_advisory_unlock($1)", migrationLockKey,
		)
	}()

	if err = app.applyGlobalMigrations(db); err != nil {
		return err
	}

	err = app.platform.ApplyMigrations(app.ctx, db)
	if err == nil {
		app.disabledApps = app.apps.ApplyMigrations(app.ctx, db)
	}
	return err
}

func (app *Application) applyGlobalMigrations(db *pgxpool.Pool) error {
	if _, err := db.Exec(app.ctx, "CREATE SCHEMA IF NOT EXISTS global"); err != nil {
		return err
	}

	goose.SetTableName("global.goose_db_version")
	goose.SetLogger(slog.NewLogLogger(app.logger.Handler(), slog.LevelInfo))
	goose.SetBaseFS(globalMigrations)

	if err := goose.SetDialect(string(goose.DialectPostgres)); err != nil {
		return err
	}

	migrationsDB := stdlib.OpenDBFromPool(db)
	return goose.Up(migrationsDB, "migrations")
}
