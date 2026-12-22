package services

import (
	"context"
	"log/slog"

	"golang.org/x/sync/singleflight"

	"tools.xdoubleu.com/apps/books/internal/repositories"
	"tools.xdoubleu.com/apps/books/internal/services/conversion"
	"tools.xdoubleu.com/apps/books/kobo"
	"tools.xdoubleu.com/apps/books/pkg/hardcover"
	"tools.xdoubleu.com/apps/books/pkg/objectstore"
	"tools.xdoubleu.com/apps/books/pkg/unicat"
	"tools.xdoubleu.com/apps/books/reader/positions"
	"tools.xdoubleu.com/apps/books/reader/webpub"
	"tools.xdoubleu.com/apps/internal/progressws"
	"tools.xdoubleu.com/internal/config"
	"tools.xdoubleu.com/internal/kit/threading"
	"tools.xdoubleu.com/internal/kit/webfetch"
	"tools.xdoubleu.com/internal/platform/auth"
	"tools.xdoubleu.com/internal/platform/jobqueue"
)

var (
	_ kobo.SyncLibrary   = (*BookService)(nil)
	_ kobo.ReadingStates = (*BookService)(nil)
	_ kobo.StoreLibrary  = (*BookService)(nil)
)

type Services struct {
	Auth       auth.Service
	Books      *BookService
	Catalog    *CatalogService
	Conversion *conversion.Service
	KEPUBQueue *conversion.KEPUBQueue
	Figures    *conversion.FigureService
	Positions  *positions.PositionService
	Physical   *positions.PhysicalService
	Progress   *ProgressService
	Library    *LibraryService
	Kobo       *kobo.Service
	KoboLog    *kobo.LogStore
	Ingest     *IngestService
	WebSocket  *progressws.Service
	WebPub     *webpub.Service
	// WikidataSeries is set once the app has its clients.
	WikidataSeries *WikidataSeriesService
}

func New(
	ctx context.Context,
	logger *slog.Logger,
	background *threading.Background,
	config config.Config,
	jobQueue *jobqueue.JobQueue,
	repositories *repositories.Repositories,
	uniCat unicat.Client,
	hardcoverClient hardcover.Client,
	objectStore objectstore.Client,
	webFetchClient webfetch.Client,
	coverFetcher CoverFetcher,
	authService auth.Service,
) *Services {
	koboSvc := kobo.NewService(repositories.KoboDevices)

	koboLog := kobo.NewLogStore()

	booksSvc := &BookService{
		logger:         logger,
		stores:         newBookStores(repositories.Books),
		seriesStore:    repositories.Books,
		bookFiles:      repositories.BookFiles,
		objectStore:    objectStore,
		readingState:   repositories.ReadingState,
		uniCat:         uniCat,
		hardcover:      hardcoverClient,
		resync:         newResyncStores(repositories.Books),
		coverFetcher:   coverFetcher,
		coverWarms:     singleflight.Group{},
		seriesCache:    newSeriesCache(),
		seriesBackfill: repositories.Books,
		physical:       nil, // set once the position service exists
	}

	conversionSvc := conversion.NewService(
		logger,
		repositories.Books,
		repositories.BookFiles,
		objectStore,
		nil, // converter: defaults to kepubify
		nil, // convertPDF: defaults to goPDFConverter (pure-Go, go-pdfium)
	)

	ingestSvc := NewIngestService(
		logger,
		repositories.Books,
		webFetchClient,
	)

	positionSvc := positions.NewPositionService(
		logger, repositories.BookFiles, objectStore, positions.TranslateBudget,
	)
	booksSvc.physical = positions.NewPhysicalService(
		logger, background, repositories.Books, repositories.ReadingState, positionSvc,
	)

	progressSvc := NewProgressService(repositories.Progress)
	kepubQueue := conversion.NewKEPUBQueue(
		logger, repositories.KEPUBRequests, conversionSvc,
	)

	return &Services{
		Auth:       authService,
		Books:      booksSvc,
		Catalog:    nil, // set once the resync job exists
		Conversion: conversionSvc,
		KEPUBQueue: kepubQueue,
		Figures:    conversion.NewFigureService(logger, repositories.BookFiles, objectStore),
		Positions:  positionSvc,
		Physical:   booksSvc.physical,
		Progress:   progressSvc,
		Library: &LibraryService{
			logger:    logger,
			books:     booksSvc,
			ingest:    ingestSvc,
			progress:  progressSvc,
			positions: positionSvc,
			physical:  booksSvc.physical,
			kepubs:    kepubQueue,
			kobo:      koboSvc,
			koboLog:   koboLog,
		},
		Kobo:           koboSvc,
		KoboLog:        koboLog,
		Ingest:         ingestSvc,
		WebPub:         webpub.NewService(repositories.BookFiles, booksSvc.openStoredZip),
		WikidataSeries: nil, // set once the app has its clients
		WebSocket: progressws.NewService(
			ctx,
			logger,
			[]string{config.WebURL},
			jobQueue,
		),
	}
}

func newBookStores(repo *repositories.BooksRepository) bookStores {
	return bookStores{
		catalog:   repo,
		userBooks: repo,
		queries:   repo,
		shelves:   repo,
		koboSync:  repo,
		koboStore: repo,
		series:    repo,
		content:   repo,
	}
}

func newResyncStores(repo *repositories.BooksRepository) resyncStores {
	return resyncStores{catalog: repo, proposals: repo, reports: repo}
}
