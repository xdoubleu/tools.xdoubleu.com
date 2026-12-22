package games

import (
	"context"
	"embed"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"tools.xdoubleu.com/apps/games/internal/jobs"
	"tools.xdoubleu.com/apps/games/internal/repositories"
	"tools.xdoubleu.com/apps/games/internal/services"
	"tools.xdoubleu.com/apps/games/pkg/steam"
	"tools.xdoubleu.com/apps/games/pkg/wikidata"
	"tools.xdoubleu.com/internal/app"
	"tools.xdoubleu.com/internal/config"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/platform/auth"
	"tools.xdoubleu.com/internal/platform/jobqueue"
	"tools.xdoubleu.com/internal/platform/observability"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

type Games struct {
	app.Base
	db           postgres.DB
	services     *services.Services
	repositories *repositories.Repositories
	// store finds recommended games; tests swap in a fake via TestSeeds.
	store steam.StoreSearcher
	// storeItems resolves a store-search hit's hashed assets; nil without a key.
	storeItems steam.WishlistClient
	jobQueue   *jobqueue.JobQueue
	// wikidata looks up game series; tests swap in a fake.
	wikidata wikidata.Client
}

func New(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
) *Games {
	if cfg.SteamAPIKey == "" {
		logger.Warn(
			"STEAM_API_KEY is not set — Steam sync will be disabled",
		)
	}

	steamFactory := func(apiKey string) steam.Client {
		return steam.New(logger, apiKey)
	}

	a := NewInner(ctx, authService, logger, cfg, db, steamFactory)
	// Only the production path resolves hashed asset URLs; tests inject a fake.
	if cfg.SteamAPIKey != "" {
		if wc, ok := steamFactory(cfg.SteamAPIKey).(steam.WishlistClient); ok {
			a.storeItems = wc
		}
	}
	return a
}

func NewInner(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	steamFactory func(apiKey string) steam.Client,
) *Games {
	//nolint:exhaustruct //jobQueue, repositories, services initialised below
	a := &Games{
		Base:     app.NewBase(ctx, authService, logger, cfg),
		db:       db,
		store:    steam.NewStore(steam.StoreURL),
		wikidata: wikidata.New(wikidata.QueryURL),
	}

	const amountOfWorkers = 1
	const jobQueueSize = 100
	a.jobQueue = jobqueue.NewJobQueue(
		a.Ctx,
		logger,
		amountOfWorkers,
		jobQueueSize,
		a.db,
	)

	a.repositories = repositories.New(a.db)
	a.services = services.New(
		a.Ctx,
		logger,
		a.Config,
		a.jobQueue,
		services.Stores{
			Games:        a.repositories.Steam,
			Flags:        a.repositories.Steam,
			Sync:         a.repositories.Steam,
			Wishlist:     a.repositories.Steam,
			Progress:     a.repositories.Progress,
			Integrations: a.repositories.Integrations,
			Series:       a.repositories.Steam,
			Wikidata:     a.repositories.Wikidata,
		},
		steamFactory,
		authService,
	)

	return a
}

func (a *Games) Start() error {
	if err := a.jobQueue.AddJob(
		observability.NewTrackedJob(
			jobs.NewSteamJob(a.services.Auth, a.services.Steam),
			a.db,
		),
		a.services.WebSocket.UpdateState,
	); err != nil {
		return err
	}

	if err := a.jobQueue.AddJob(
		observability.NewTrackedJob(
			jobs.NewWikidataSeriesJob(a.repositories.Wikidata, a.wikidata),
			a.db,
		),
		a.services.WebSocket.UpdateState,
	); err != nil {
		return err
	}

	a.services.WebSocket.RegisterTopics(a.jobQueue.FetchJobIDs())
	return nil
}

// Shutdown drains background tasks, then the job queue.
func (a *Games) Shutdown(ctx context.Context) error {
	return errors.Join(a.Base.Shutdown(ctx), a.jobQueue.Wait(ctx))
}

func (a *Games) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
}

func (a *Games) GetName() string {
	return "games"
}

func (a *Games) GetDisplayName() string {
	return "Games"
}
