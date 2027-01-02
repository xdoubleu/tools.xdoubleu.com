package books

import (
	"context"
	"embed"
	"errors"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tools.xdoubleu.com/apps/books/api/inbound/jobs"
	"tools.xdoubleu.com/apps/books/api/inbound/kobo"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/coverfetch"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/githubrelease"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/hardcover"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/objectstore"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/pocketid"
	booksdb "tools.xdoubleu.com/apps/books/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/unicat"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/wikidata"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/apps/books/api/internal/services/conversion"
	"tools.xdoubleu.com/apps/books/api/internal/services/gatewaykeys"
	"tools.xdoubleu.com/apps/books/api/internal/services/kobokeys"
	"tools.xdoubleu.com/common/api/app"
	"tools.xdoubleu.com/common/api/auth"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/jobqueue"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/webfetch"
	"tools.xdoubleu.com/common/api/observability"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

// userAgent identifies the books app's web fetches to origin servers.
const userAgent = "tools.xdoubleu.com reading-library bot"

type Books struct {
	app.Base
	db             postgres.DB
	clients        Clients
	services       *services.Services
	kobo           *kobo.Protocol
	repositories   *booksdb.Repositories
	jobQueue       *jobqueue.JobQueue
	resyncBooksJob *jobs.ResyncMetadataJob
	seriesJob      *jobs.SeriesBackfillJob
	wikidataJob    *jobs.WikidataSeriesJob
	storageScanJob *jobs.StorageScanJob
	figuresJob     *jobs.FigureAnalysisJob
	kepubJob       *jobs.KEPUBConversionJob
}

func New(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
) *Books {
	if (cfg.R2Endpoint == "" && cfg.R2AccountID == "") || cfg.R2AccessKeyID == "" ||
		cfg.R2SecretKey == "" || cfg.R2Bucket == "" {
		logger.Warn(
			"R2 object store is not fully configured — book file uploads will fail;" +
				" set BOOKS_R2_ENDPOINT, BOOKS_R2_ACCESS_KEY_ID," +
				" BOOKS_R2_SECRET_ACCESS_KEY, BOOKS_R2_BUCKET",
		)
	}

	// Hardcover needs a token; nil disables it (providers are nil-checked).
	var hardcoverClient services.HardcoverClient
	if cfg.HardcoverAPIKey == "" {
		logger.Warn(
			"HARDCOVER_API_KEY is not set — Hardcover metadata source is disabled",
		)
	} else {
		hardcoverClient = hardcover.New(logger, cfg.HardcoverAPIKey)
	}

	endpoint := cfg.R2Endpoint
	if endpoint == "" {
		endpoint = "https://" + cfg.R2AccountID + ".r2.cloudflarestorage.com"
	}
	webFetchClient := webfetch.New(logger, userAgent, cfg.Env != config.ProdEnv)

	clients := Clients{
		UniCat:    unicat.New(logger),
		Wikidata:  wikidata.New(logger),
		Hardcover: hardcoverClient,
		ObjectStore: objectstore.NewR2(
			endpoint,
			cfg.R2AccessKeyID,
			cfg.R2SecretKey,
			cfg.R2Bucket,
		),
		WebFetch:         webFetchClient,
		UpdateFeed:       githubrelease.New(cfg.Env),
		KoboStoreBaseURL: "https://storeapi.kobo.com",
		PublicAPIBaseURL: cfg.APIURL,
	}

	return NewInner(ctx, authService, logger, cfg, db, clients)
}

func NewInner(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	clients Clients,
) *Books {
	//nolint:exhaustruct //jobQueue, repositories, services initialised below
	a := &Books{
		Base:    app.NewBase(ctx, authService, logger, cfg),
		db:      db,
		clients: clients,
	}

	const amountOfWorkers = 2
	const jobQueueSize = 100
	a.jobQueue = jobqueue.NewJobQueue(
		a.Ctx,
		logger,
		amountOfWorkers,
		jobQueueSize,
		a.db,
	)

	a.repositories = booksdb.New(a.db)
	a.services = services.New(
		a.Ctx,
		logger,
		a.Background,
		a.Config,
		a.jobQueue,
		services.Stores{
			Books:         a.repositories.Books,
			BookFiles:     a.repositories.BookFiles,
			ReadingState:  a.repositories.ReadingState,
			Progress:      a.repositories.Progress,
			KoboDevices:   a.repositories.KoboDevices,
			KEPUBRequests: a.repositories.KEPUBRequests,
		},
		clients.UniCat,
		clients.Hardcover,
		clients.ObjectStore,
		clients.WebFetch,
		coverfetch.New(cfg.Env),
		authService,
	)
	if clients.UpdateFeed == nil {
		clients.UpdateFeed = githubrelease.New(cfg.Env)
	}
	a.services.UpdateFeed = clients.UpdateFeed
	a.kobo = kobo.NewProtocol(kobo.Deps{
		Library:          a.services.Books,
		Positions:        a.services.Positions,
		KEPUBs:           kepubs{a.services.Conversion, a.services.KEPUBQueue},
		Background:       a.Background,
		Logger:           logger,
		StoreBaseURL:     clients.KoboStoreBaseURL,
		PublicAPIBaseURL: clients.PublicAPIBaseURL,
	})
	a.resyncBooksJob = jobs.NewResyncMetadataJob(
		a.services.Books,
		a.services.WebSocket,
	)
	a.seriesJob = jobs.NewSeriesBackfillJob(a.services.Books)
	a.services.WikidataSeries = services.NewWikidataSeriesService(
		logger, a.repositories.Books, clients.Wikidata,
	)
	a.wikidataJob = jobs.NewWikidataSeriesJob(a.services.WikidataSeries)
	a.storageScanJob = jobs.NewStorageScanJob(
		clients.ObjectStore,
		a.repositories.BookFiles,
	)
	control := resyncControl{
		job: a.resyncBooksJob, storageScan: a.storageScanJob, queue: a.jobQueue,
	}
	a.services.Catalog = services.NewCatalogService(
		logger,
		a.services.Books,
		a.services.Progress,
		control,
		a.services.WikidataSeries,
		control,
	)
	a.figuresJob = jobs.NewFigureAnalysisJob(a.services.Figures)
	a.kepubJob = jobs.NewKEPUBConversionJob(a.services.KEPUBQueue)
	publicURL, address := os.Getenv("POCKET_ID_URL"), os.Getenv("POCKET_ID_ADDRESS")
	if publicURL != "" && address != "" {
		a.services.KoboKeys = kobokeys.New(
			a.services.Kobo,
			pocketid.NewKobo(publicURL, address, webURL+"/kobo/callback"),
		)
		a.services.GatewayKeys = gatewaykeys.New(
			pocketid.NewKoboGateway(publicURL, address, webURL+"/kobo-gateway/callback"),
		)
	}

	return a
}

// resyncControl adapts the background jobs and the queue to the services.
type resyncControl struct {
	job         *jobs.ResyncMetadataJob
	storageScan *jobs.StorageScanJob
	queue       *jobqueue.JobQueue
}

func (r resyncControl) Start(force bool) {
	r.job.Arm(force)
	r.queue.ForceRun(r.job.ID())
}

func (r resyncControl) Cancel() {
	r.job.Cancel()
}

func (r resyncControl) StartStorageScan() {
	r.queue.ForceRun(r.storageScan.ID())
}

// kepubs adapts the conversion service and queue to kobo.KEPUBs.
type kepubs struct {
	*conversion.Service
	*conversion.KEPUBQueue
}

func (a *Books) Start() error {
	if err := a.jobQueue.AddJob(
		observability.NewTrackedJob(a.resyncBooksJob, a.db),
		a.services.WebSocket.UpdateState,
	); err != nil {
		return err
	}

	noop := func(_ string, _ bool, _ *time.Time) {}
	if err := a.jobQueue.AddJob(
		observability.NewTrackedJob(a.seriesJob, a.db),
		noop,
	); err != nil {
		return err
	}
	if err := a.jobQueue.AddJob(
		observability.NewTrackedJob(a.wikidataJob, a.db),
		noop,
	); err != nil {
		return err
	}
	if err := a.jobQueue.AddJob(
		observability.NewTrackedJob(a.storageScanJob, a.db),
		noop,
	); err != nil {
		return err
	}

	a.services.WebSocket.RegisterTopics(a.jobQueue.FetchJobIDs())
	return nil
}

// StartWorkers registers the memory-heavy jobs.
func (a *Books) StartWorkers() error {
	noop := func(_ string, _ bool, _ *time.Time) {}
	if err := a.jobQueue.AddJob(
		observability.NewTrackedJob(a.figuresJob, a.db),
		noop,
	); err != nil {
		return err
	}
	return a.jobQueue.AddJob(
		observability.NewTrackedJob(a.kepubJob, a.db),
		noop,
	)
}

// Shutdown drains background tasks, then the job queue.
func (a *Books) Shutdown(ctx context.Context) error {
	return errors.Join(a.Base.Shutdown(ctx), a.jobQueue.Wait(ctx))
}

func (a *Books) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
}

func (a *Books) GetName() string {
	return "books"
}

func (a *Books) GetDisplayName() string {
	return "Books"
}
