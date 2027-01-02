package services

import (
	"context"
	"log/slog"

	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/jobqueue"
	"tools.xdoubleu.com/common/api/progressws"
)

type Services struct {
	Steam     *SteamService
	Progress  *ProgressService
	Accounts  *AccountsService
	Library   *LibraryService
	Series    *SeriesService
	Wikidata  *WikidataService
	WebSocket *progressws.Service
}

func New(
	ctx context.Context,
	logger *slog.Logger,
	config config.Config,
	jobQueue *jobqueue.JobQueue,
	stores Stores,
	steamFactory func(apiKey string) SteamClient,
	steamAccounts SteamAccounts,
) *Services {
	accounts := NewAccountsService(steamAccounts)

	steamSvc := &SteamService{
		logger:        logger,
		clientFactory: steamFactory,
		steamAPIKey:   config.SteamAPIKey,
		steam:         stores.Steam,
		accounts:      accounts,
	}

	progress := NewProgressService(stores.Progress, steamSvc)

	return &Services{
		Steam:    steamSvc,
		Progress: progress,
		Accounts: accounts,
		Library:  NewLibraryService(steamSvc, progress),
		Series:   NewSeriesService(stores.Series),
		Wikidata: &WikidataService{store: stores.Wikidata},
		WebSocket: progressws.NewService(
			ctx,
			logger,
			[]string{config.WebURL},
			jobQueue,
		),
	}
}
