package services

import (
	"context"
	"log/slog"

	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/jobqueue"
	"tools.xdoubleu.com/platform/api/progressws"
)

type Services struct {
	Auth         auth.Service
	Steam        *SteamService
	Progress     *ProgressService
	Integrations *IntegrationsService
	Library      *LibraryService
	Series       *SeriesService
	Wikidata     *WikidataService
	WebSocket    *progressws.Service
}

func New(
	ctx context.Context,
	logger *slog.Logger,
	config config.Config,
	jobQueue *jobqueue.JobQueue,
	stores Stores,
	steamFactory func(apiKey string) SteamClient,
	authService auth.Service,
) *Services {
	integrations := &IntegrationsService{
		repo: stores.Integrations,
	}

	steamSvc := &SteamService{
		logger:        logger,
		clientFactory: steamFactory,
		steamAPIKey:   config.SteamAPIKey,
		steam:         stores.Steam,
		integrations:  integrations,
	}

	progress := NewProgressService(stores.Progress, steamSvc)

	return &Services{
		Auth:         authService,
		Steam:        steamSvc,
		Progress:     progress,
		Integrations: integrations,
		Library:      NewLibraryService(steamSvc, progress),
		Series:       NewSeriesService(stores.Series),
		Wikidata:     &WikidataService{store: stores.Wikidata},
		WebSocket: progressws.NewService(
			ctx,
			logger,
			[]string{config.WebURL},
			jobQueue,
		),
	}
}
