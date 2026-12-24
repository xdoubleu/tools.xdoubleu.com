package services

import (
	"tools.xdoubleu.com/apps/books/internal/services/kobodevices"
	"context"
	"log/slog"

	"golang.org/x/sync/singleflight"

	"tools.xdoubleu.com/apps/books/internal/services/conversion"
	"tools.xdoubleu.com/apps/books/kobo"
	"tools.xdoubleu.com/apps/books/pkg/hardcover"
	"tools.xdoubleu.com/apps/books/pkg/objectstore"
	"tools.xdoubleu.com/apps/books/pkg/unicat"
	"tools.xdoubleu.com/apps/books/reader/positions"
	"tools.xdoubleu.com/apps/books/reader/webpub"
	"tools.xdoubleu.com/apps/internal/progresshistory"
	"tools.xdoubleu.com/apps/internal/progressws"
	"tools.xdoubleu.com/internal/config"
	"tools.xdoubleu.com/internal/kit/threading"
	"tools.xdoubleu.com/internal/kit/webfetch"
	"tools.xdoubleu.com/internal/platform/auth"
	"tools.xdoubleu.com/internal/platform/jobqueue"
)

// Stores are the persistence ports the services run on.
type Stores struct {
	Books         booksRepository
	BookFiles     bookFilesRepository
	ReadingState  readingStateRepository
	Progress      progresshistory.Repository
	KoboDevices   kobodevices.DeviceStore
	KEPUBRequests conversion.KEPUBRequestStore
}

type booksRepository interface {
	BookStore
	SeriesStore
	ResyncSource
	SeriesBackfillStore
	ingestStore
	conversion.BookStore
	positions.CopyStore
}

type bookFilesRepository interface {
	BookFileStore
	conversion.BookFileStore
	positions.FileStore
	webpub.BookFileStore
}

type readingStateRepository interface {
	ReadingStateStore
	positions.StateStore
}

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
	Kobo       *kobodevices.Service
	KoboLog    *kobodevices.LogStore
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
	stores Stores,
	uniCat unicat.Client,
	hardcoverClient hardcover.Client,
	objectStore objectstore.Client,
	webFetchClient webfetch.Client,
	coverFetcher CoverFetcher,
	authService auth.Service,
) *Services {
	koboSvc := kobodevices.NewService(stores.KoboDevices)

	koboLog := kobodevices.NewLogStore()

	booksSvc := &BookService{
		logger:         logger,
		books:          stores.Books,
		seriesStore:    stores.Books,
		bookFiles:      stores.BookFiles,
		objectStore:    objectStore,
		readingState:   stores.ReadingState,
		uniCat:         uniCat,
		hardcover:      hardcoverClient,
		resyncSource:   stores.Books,
		coverFetcher:   coverFetcher,
		coverWarms:     singleflight.Group{},
		seriesCache:    newSeriesCache(),
		seriesBackfill: stores.Books,
		physical:       nil, // set once the position service exists
	}

	conversionSvc := conversion.NewService(
		logger,
		stores.Books,
		stores.BookFiles,
		objectStore,
		nil, // converter: defaults to kepubify
		nil, // convertPDF: defaults to goPDFConverter (pure-Go, go-pdfium)
	)

	ingestSvc := NewIngestService(
		logger,
		stores.Books,
		webFetchClient,
	)

	positionSvc := positions.NewPositionService(
		logger, stores.BookFiles, objectStore, positions.TranslateBudget,
	)
	booksSvc.physical = positions.NewPhysicalService(
		logger, background, stores.Books, stores.ReadingState, positionSvc,
	)

	progressSvc := NewProgressService(stores.Progress)
	kepubQueue := conversion.NewKEPUBQueue(
		logger, stores.KEPUBRequests, conversionSvc,
	)

	return &Services{
		Auth:       authService,
		Books:      booksSvc,
		Catalog:    nil, // set once the resync job exists
		Conversion: conversionSvc,
		KEPUBQueue: kepubQueue,
		Figures:    conversion.NewFigureService(logger, stores.BookFiles, objectStore),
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
		WebPub:         webpub.NewService(stores.BookFiles, booksSvc.openStoredZip),
		WikidataSeries: nil, // set once the app has its clients
		WebSocket: progressws.NewService(
			ctx,
			logger,
			[]string{config.WebURL},
			jobQueue,
		),
	}
}
