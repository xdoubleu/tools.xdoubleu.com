package games

import (
	"context"
	"embed"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"tools.xdoubleu.com/apps/games/api/inbound/jobs"
	gamesdb "tools.xdoubleu.com/apps/games/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/games/api/internal/outbound/steam"
	"tools.xdoubleu.com/apps/games/api/internal/outbound/wikidata"
	"tools.xdoubleu.com/apps/games/api/internal/services"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/app"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/connections"
	"tools.xdoubleu.com/platform/api/jobqueue"
	"tools.xdoubleu.com/platform/api/observability"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

type Games struct {
	app.Base
	db           postgres.DB
	services     *services.Services
	repositories *gamesdb.Repositories
	// store finds recommended games; tests swap in a fake via TestSeeds.
	store services.SteamCatalog
	// storeItems resolves a store-search hit's hashed assets; nil without a key.
	storeItems services.SteamWishlistClient
	jobQueue   *jobqueue.JobQueue
	// wikidata looks up game series; tests swap in a fake.
	wikidata services.SeriesSource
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
			"GAMES_STEAM_API_KEY is not set — Steam sync will be disabled",
		)
	}

	steamFactory := func(apiKey string) services.SteamClient {
		return steam.New(logger, apiKey)
	}

	a := NewInner(
		ctx, authService, logger, cfg, db, steamFactory,
		connectionsSteam{client: connections.NewClient(
			cfg.ConnectionsAddress, cfg.GamesConnectionsKey,
		)},
	)
	// Only the production path resolves hashed asset URLs; tests inject a fake.
	if cfg.SteamAPIKey != "" {
		if wc, ok := steamFactory(cfg.SteamAPIKey).(services.SteamWishlistClient); ok {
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
	steamFactory func(apiKey string) services.SteamClient,
	steamAccounts services.SteamAccounts,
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

	a.repositories = gamesdb.New(a.db)
	a.services = services.New(
		a.Ctx,
		logger,
		a.Config,
		a.jobQueue,
		services.Stores{
			Steam:    a.repositories.Steam,
			Progress: a.repositories.Progress,
			Series:   a.repositories.Steam,
			Wikidata: a.repositories.Wikidata,
		},
		steamFactory,
		steamAccounts,
	)

	return a
}

func (a *Games) Start() error {
	if err := a.jobQueue.AddJob(
		observability.NewTrackedJob(
			jobs.NewSteamJob(a.services.Accounts, a.services.Steam),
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

// connectionsSteam asks Connections for a person's Steam account.
type connectionsSteam struct {
	client *connections.Client
}

func (c connectionsSteam) SteamID(
	ctx context.Context, userID string,
) (string, error) {
	return c.client.PersonalToken(ctx, userID, "steam")
}

func (c connectionsSteam) SteamPlayers(ctx context.Context) ([]string, error) {
	return c.client.People(ctx, "steam")
}
