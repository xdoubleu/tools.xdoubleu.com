package services

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
)

// BookStore is the book, library and Kobo-state storage BookService uses.
type BookStore interface {
	catalogReader
	catalogWriter
	libraryReader
	libraryWriter
	shelfStore
	koboSyncStore
	koboStoreBooks
}

// catalogReader reads catalog books.
type catalogReader interface {
	GetBookByID(ctx context.Context, bookID uuid.UUID) (*domain.Book, error)
	GetBooksByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.Book, error)
	GetBookContentHTML(
		ctx context.Context,
		userID string,
		bookID uuid.UUID,
	) (*string, error)
	GetCatalogBookByISBN13(ctx context.Context, isbn13 string) (*domain.Book, error)
	GetCatalogWithUserOverlay(
		ctx context.Context,
		userID string,
	) ([]domain.UserBook, error)
	ListCatalogBooks(ctx context.Context) ([]domain.Book, error)
	GetSourceStats(ctx context.Context) (*domain.SourceStats, error)
	ListBooksInExactSources(
		ctx context.Context,
		sources []string,
	) ([]domain.Book, error)
	ListResyncProposals(ctx context.Context) ([]domain.ResyncProposalRow, error)
}

// catalogWriter changes catalog books.
type catalogWriter interface {
	UpsertBook(ctx context.Context, book domain.Book) (*domain.Book, error)
	BatchUpsert(
		ctx context.Context,
		userID string,
		books []domain.Book,
		userBooks []domain.UserBook,
	) error
	UpdateBookByID(ctx context.Context, book domain.Book) error
	DeleteOrphanedBook(ctx context.Context, bookID uuid.UUID) (bool, error)
	SetBookContentHTML(ctx context.Context, bookID uuid.UUID, html string) error
	SetBookSeries(
		ctx context.Context,
		bookID uuid.UUID,
		series *domain.BookSeries,
	) error
	SetSeriesTotals(ctx context.Context, totals map[string]int) error
}

// libraryReader reads a user's library.
type libraryReader interface {
	GetUserBook(
		ctx context.Context,
		userID string,
		bookID uuid.UUID,
	) (*domain.UserBook, error)
	GetLibrary(ctx context.Context, userID string) ([]domain.UserBook, error)
	SearchLibrary(
		ctx context.Context,
		userID string,
		query string,
		limit int32,
		offset int32,
	) ([]domain.UserBook, bool, error)
	GetByStatus(
		ctx context.Context,
		userID string,
		status string,
	) ([]domain.UserBook, error)
	GetFinishedDates(ctx context.Context, userID string) ([]time.Time, error)
	FindUserBookByISBN13(
		ctx context.Context,
		userID string,
		isbn13 string,
	) (*domain.UserBook, error)
	FindUserBookByTitleAndAuthor(
		ctx context.Context,
		userID string,
		title string,
		author string,
	) (*domain.UserBook, error)
	ListUserBookOwners(ctx context.Context, bookIDs []uuid.UUID) ([]string, error)
	ListUserBooksInSeries(
		ctx context.Context,
		userID string,
		name string,
	) ([]domain.UserBook, error)
	ListUserBooksInSeriesNames(
		ctx context.Context,
		userID string,
		names []string,
	) (map[string][]domain.UserBook, error)
}

// libraryWriter changes a user's library.
type libraryWriter interface {
	UpsertUserBook(ctx context.Context, ub domain.UserBook) error
	DeleteUserBook(ctx context.Context, userID string, bookID uuid.UUID) error
	UpdateFinishedAt(
		ctx context.Context,
		userID string,
		bookID uuid.UUID,
		finishedAt []time.Time,
	) error
	UpdateUserBookAddedAt(
		ctx context.Context,
		userID string,
		bookID uuid.UUID,
		addedAt time.Time,
	) error
	UpdateProgress(
		ctx context.Context,
		userID string,
		bookID uuid.UUID,
		mode string,
		currentPage int,
		progressPercent int,
	) error
	UpdateLibraryProgress(
		ctx context.Context,
		userID string,
		bookID uuid.UUID,
		percent int,
	) error
}

// shelfStore keeps a user's shelves and tags.
type shelfStore interface {
	ListShelves(ctx context.Context, userID string) ([]string, error)
	EnsureShelf(ctx context.Context, userID string, name string) error
	RenameShelf(
		ctx context.Context,
		userID string,
		oldName string,
		newName string,
	) (uint32, error)
	DeleteShelf(
		ctx context.Context,
		userID string,
		oldName string,
		targetName string,
	) (uint32, error)
	UpdateTags(
		ctx context.Context,
		userID string,
		bookID uuid.UUID,
		tags []string,
		koboSync bool,
	) error
	RenameTag(
		ctx context.Context,
		userID string,
		oldName string,
		newName string,
	) (uint32, error)
	DeleteTag(ctx context.Context, userID string, name string) (uint32, error)
}

// koboSyncStore keeps what Kobo devices sync.
type koboSyncStore interface {
	ListKoboSyncBooks(ctx context.Context, userID string) ([]domain.KoboSyncBook, error)
	GetKoboSyncBook(
		ctx context.Context,
		userID string,
		bookID uuid.UUID,
	) (domain.KoboSyncBook, error)
	ListKoboRemovals(ctx context.Context, userID string) ([]domain.KoboRemoval, error)
	UpsertKoboRemoval(ctx context.Context, userID string, bookID uuid.UUID) error
	DeleteKoboRemoval(ctx context.Context, userID string, bookID uuid.UUID) error
	UpdateKoboLastSynced(
		ctx context.Context,
		userID string,
		bookID uuid.UUID,
		converterVersion int16,
		coverImageID string,
	) error
}

// koboStoreBooks keeps books bought in the Kobo store.
type koboStoreBooks interface {
	GetKoboStoreBook(
		ctx context.Context,
		userID string,
		entitlementID string,
	) (*domain.KoboStoreBook, error)
	ListKoboStoreBooks(
		ctx context.Context,
		userID string,
	) ([]domain.KoboStoreBookStatus, error)
	UpsertKoboStoreBook(
		ctx context.Context,
		userID string,
		sb domain.KoboStoreBook,
	) error
	RecordKoboStoreOutcome(
		ctx context.Context,
		userID string,
		reading domain.KoboStoreReading,
		outcome domain.KoboStoreOutcome,
	) error
}

// SeriesStore is the series-entry storage BookService uses.
type SeriesStore interface {
	AddSeriesEntry(ctx context.Context, userID string, name string) error
	DropSeries(ctx context.Context, userID string, name string) error
	UndoDropSeries(ctx context.Context, userID string, name string) error
	SetSeriesNotASeries(
		ctx context.Context, userID string, name string, notASeries bool,
	) error
	ListSeriesEntries(ctx context.Context, userID string) ([]domain.SeriesEntry, error)
	ListStartedSeriesNames(ctx context.Context, userID string) ([]string, error)
}

// BookFileStore is the stored-file storage BookService uses.
type BookFileStore interface {
	CountByStorageKey(ctx context.Context, storageKey string) (int64, error)
	DeleteByUserBook(
		ctx context.Context,
		userID string,
		bookID uuid.UUID,
	) (int64, error)
	FilesByUser(
		ctx context.Context,
		userID string,
	) (map[uuid.UUID]domain.LibraryFiles, error)
	FindByChecksum(
		ctx context.Context,
		userID string,
		bookID uuid.UUID,
		format string,
		checksum string,
	) (*domain.BookFile, error)
	FindByChecksumForUser(
		ctx context.Context,
		userID string,
		checksum string,
	) (*domain.BookFile, error)
	FindByChecksumGlobal(ctx context.Context, checksum string) (*domain.BookFile, error)
	GetByBookAndFormat(
		ctx context.Context,
		userID string,
		bookID uuid.UUID,
		format string,
	) (*domain.BookFile, error)
	Insert(ctx context.Context, f domain.BookFile) (*domain.BookFile, error)
	ListByBook(
		ctx context.Context,
		userID string,
		bookID uuid.UUID,
	) ([]domain.BookFile, error)
	RepointAndDedup(
		ctx context.Context,
		userID string,
		fromBookID uuid.UUID,
		toBookID uuid.UUID,
	) ([]string, error)
}

// ReadingStateStore is the per-user reading-state storage BookService uses.
type ReadingStateStore interface {
	ClearKoboLocation(
		ctx context.Context,
		userID string,
		bookID uuid.UUID,
		loc domain.KoboLocation,
	) error
	DeleteByBook(ctx context.Context, userID string, bookID uuid.UUID) error
	Get(
		ctx context.Context,
		userID string,
		bookID uuid.UUID,
	) (*domain.BookReadingState, error)
	ListByUser(ctx context.Context, userID string) ([]domain.BookReadingState, error)
	ListKoboDeviceHeld(
		ctx context.Context,
		deviceID string,
	) (map[uuid.UUID]time.Time, error)
	MarkKoboDeviceHeld(
		ctx context.Context,
		deviceID string,
		bookIDs []uuid.UUID,
		updatedAts []time.Time,
	) error
	SetPositionForKoboLocation(
		ctx context.Context,
		userID string,
		bookID uuid.UUID,
		loc domain.KoboLocation,
		pos domain.ReadingPosition,
	) error
	Upsert(ctx context.Context, state domain.BookReadingState) error
	UpsertIfNewer(
		ctx context.Context,
		state domain.BookReadingState,
	) (*time.Time, error)
}

// ingestStore is the content storage IngestService writes backfilled articles to.
type ingestStore interface {
	SetBookContentHTML(ctx context.Context, bookID uuid.UUID, html string) error
}

// CoverFetcher downloads a cover image from a URL that can be user-supplied.
// It fails on a non-2xx response or a body over maxBytes.
type CoverFetcher interface {
	Fetch(ctx context.Context, url string, maxBytes int) ([]byte, error)
}
