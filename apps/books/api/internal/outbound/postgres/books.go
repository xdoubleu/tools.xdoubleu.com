package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/pagination"
)

type BooksRepository struct {
	db postgres.DB
}

func (repo *BooksRepository) UpsertBook(
	ctx context.Context,
	book domain.Book,
) (*domain.Book, error) {
	seriesName, seriesPosition, seriesPositionEnd, seriesTotal := seriesColumns(
		book.Series,
	)
	pageCount, err := pgInt(book.PageCount)
	if err != nil {
		return nil, err
	}
	total, err := pgInt(seriesTotal)
	if err != nil {
		return nil, err
	}
	row, err := sqlc.New(repo.db).UpsertBook(ctx, sqlc.UpsertBookParams{
		Title:             book.Title,
		Authors:           book.Authors,
		Isbn13:            book.ISBN13,
		CoverUrl:          book.CoverURL,
		Description:       book.Description,
		PageCount:         pageCount,
		MetadataSource:    book.MetadataSource,
		SourceUrl:         book.SourceURL,
		SeriesName:        seriesName,
		SeriesPosition:    pgFloat(seriesPosition),
		SeriesTotal:       total,
		SeriesPositionEnd: pgFloat(seriesPositionEnd),
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return bookFromModel(row), nil
}

func (repo *BooksRepository) FindBookByTitleAndAuthor(
	ctx context.Context,
	title string,
	author string,
) (*domain.Book, error) {
	row, err := sqlc.New(repo.db).FindBookByTitleAndAuthor(
		ctx,
		sqlc.FindBookByTitleAndAuthorParams{Title: title, Author: author},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return bookFromModel(row.BooksBook), nil
}

// GetBookByID returns the book with the given ID, or ErrResourceNotFound.
func (repo *BooksRepository) GetBookByID(
	ctx context.Context,
	bookID uuid.UUID,
) (*domain.Book, error) {
	row, err := sqlc.New(repo.db).GetBookByID(ctx, bookID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return bookFromModel(row.BooksBook), nil
}

// GetCatalogBookByISBN13 returns the catalog book with the ISBN-13, or
// ErrResourceNotFound.
func (repo *BooksRepository) GetCatalogBookByISBN13(
	ctx context.Context,
	isbn13 string,
) (*domain.Book, error) {
	row, err := sqlc.New(repo.db).GetCatalogBookByISBN13(ctx, &isbn13)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return bookFromModel(row.BooksBook), nil
}

// UpdateBookByID overwrites a book's catalog fields by primary key only, never
// the isbn13 index, so it is safe when the resolved ISBN differs.
func (repo *BooksRepository) UpdateBookByID(
	ctx context.Context,
	book domain.Book,
) error {
	seriesName, seriesPosition, seriesPositionEnd, seriesTotal := seriesColumns(
		book.Series,
	)
	pageCount, err := pgInt(book.PageCount)
	if err != nil {
		return err
	}
	total, err := pgInt(seriesTotal)
	if err != nil {
		return err
	}
	err = sqlc.New(repo.db).UpdateBookByID(ctx, sqlc.UpdateBookByIDParams{
		Title:             book.Title,
		Authors:           book.Authors,
		Isbn13:            book.ISBN13,
		CoverUrl:          book.CoverURL,
		Description:       book.Description,
		PageCount:         pageCount,
		SourceUrl:         book.SourceURL,
		SeriesName:        seriesName,
		SeriesPosition:    pgFloat(seriesPosition),
		SeriesTotal:       total,
		SeriesPositionEnd: pgFloat(seriesPositionEnd),
		BookID:            book.ID,
	})
	return postgres.PgxErrorToHTTPError(err)
}

// DeleteOrphanedBook deletes a catalog book only when no user_books row
// references it, reporting whether it did (so callers clean up R2).
func (repo *BooksRepository) DeleteOrphanedBook(
	ctx context.Context,
	bookID uuid.UUID,
) (bool, error) {
	affected, err := sqlc.New(repo.db).DeleteOrphanedBook(ctx, bookID)
	if err != nil {
		return false, postgres.PgxErrorToHTTPError(err)
	}
	return affected > 0, nil
}

func (repo *BooksRepository) UpsertUserBook(
	ctx context.Context,
	ub domain.UserBook,
) error {
	posJSON, err := json.Marshal(ub.ShelfPositions)
	if err != nil {
		return err
	}

	err = sqlc.New(repo.db).UpsertUserBook(ctx, sqlc.UpsertUserBookParams{
		UserID:         ub.UserID,
		BookID:         ub.BookID,
		Status:         ub.Status,
		Tags:           ub.Tags,
		ShelfPositions: posJSON,
		Rating:         pgInt16Ptr(ub.Rating),
		FinishedAt:     ub.FinishedAt,
		AddedAt:        nullTime(ub.AddedAt),
	})
	return postgres.PgxErrorToHTTPError(err)
}

// UpdateUserBookAddedAt overwrites added_at on an existing user_book; the
// upsert's ON CONFLICT never touches added_at.
func (repo *BooksRepository) UpdateUserBookAddedAt(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	addedAt time.Time,
) error {
	err := sqlc.New(repo.db).UpdateUserBookAddedAt(
		ctx,
		sqlc.UpdateUserBookAddedAtParams{
			UserID: userID, BookID: bookID, AddedAt: addedAt,
		},
	)
	return postgres.PgxErrorToHTTPError(err)
}

func (repo *BooksRepository) GetByStatus(
	ctx context.Context,
	userID string,
	status string,
) ([]domain.UserBook, error) {
	rows, err := sqlc.New(repo.db).GetUserBooksByStatus(
		ctx,
		sqlc.GetUserBooksByStatusParams{UserID: userID, Status: status},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return userBookListFromRows(rows, func(r sqlc.GetUserBooksByStatusRow) (
		sqlc.BooksUserBook, sqlc.BooksBook,
	) {
		return r.BooksUserBook, r.BooksBook
	})
}

func (repo *BooksRepository) GetLibrary(
	ctx context.Context,
	userID string,
) ([]domain.UserBook, error) {
	rows, err := sqlc.New(repo.db).GetLibrary(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return userBookListFromRows(rows, func(r sqlc.GetLibraryRow) (
		sqlc.BooksUserBook, sqlc.BooksBook,
	) {
		return r.BooksUserBook, r.BooksBook
	})
}

func (repo *BooksRepository) GetFinishedDates(
	ctx context.Context,
	userID string,
) ([]time.Time, error) {
	dates, err := sqlc.New(repo.db).GetFinishedDates(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	if len(dates) == 0 {
		return nil, nil
	}
	return dates, nil
}

func (repo *BooksRepository) BatchUpsert(
	ctx context.Context,
	userID string,
	books []domain.Book,
	userBooks []domain.UserBook,
) error {
	if len(books) == 0 {
		return nil
	}

	if len(books) != len(userBooks) {
		return fmt.Errorf(
			"books and userBooks length mismatch: %d vs %d",
			len(books),
			len(userBooks),
		)
	}

	q := sqlc.New(repo.db)

	// 1. Upsert books.
	bookIDs := make([]uuid.UUID, len(books))
	for i, book := range books {
		pageCount, err := pgInt(book.PageCount)
		if err != nil {
			return fmt.Errorf("book upsert failed at index %d: %w", i, err)
		}
		id, err := q.UpsertBatchBook(ctx, sqlc.UpsertBatchBookParams{
			Title:       book.Title,
			Authors:     book.Authors,
			Isbn13:      book.ISBN13,
			CoverUrl:    book.CoverURL,
			Description: book.Description,
			PageCount:   pageCount,
		})
		if err != nil {
			return fmt.Errorf("book upsert failed at index %d: %w", i, err)
		}
		bookIDs[i] = id
	}

	// 2. Assign book IDs.
	for i := range userBooks {
		userBooks[i].BookID = bookIDs[i]
	}

	// 3. Upsert user_books.
	for i, ub := range userBooks {
		posJSON, err := json.Marshal(ub.ShelfPositions)
		if err != nil {
			return fmt.Errorf("marshal shelf positions: %w", err)
		}
		err = q.UpsertBatchUserBook(ctx, sqlc.UpsertBatchUserBookParams{
			UserID:         userID,
			BookID:         ub.BookID,
			Status:         ub.Status,
			Tags:           ub.Tags,
			ShelfPositions: posJSON,
			Rating:         pgInt16Ptr(ub.Rating),
			FinishedAt:     ub.FinishedAt,
			AddedAt:        nullTime(ub.AddedAt),
		})
		if err != nil {
			return fmt.Errorf("user_book upsert failed at index %d: %w", i, err)
		}
	}

	return nil
}

// GetUserBook fetches a single user_book by user and book ID.
func (repo *BooksRepository) GetUserBook(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) (*domain.UserBook, error) {
	row, err := sqlc.New(repo.db).GetUserBook(
		ctx,
		sqlc.GetUserBookParams{UserID: userID, BookID: bookID},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	ub, err := userBookFromModels(row.BooksUserBook, row.BooksBook)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &ub, nil
}

// SearchLibrary requires every query word to match the title or an author, so
// "Dune Herbert" matches title "Dune" by author "Herbert".
func (repo *BooksRepository) SearchLibrary(
	ctx context.Context,
	userID string,
	query string,
	limit int32,
	offset int32,
) ([]domain.UserBook, bool, error) {
	safeLimit, sqlLimit := pagination.Clamp(limit)
	tokens := strings.Fields(query)

	rows, err := sqlc.New(repo.db).SearchLibrary(ctx, sqlc.SearchLibraryParams{
		UserID:      userID,
		Tokens:      tokens,
		LimitValue:  int32(sqlLimit), //nolint:gosec // clamped page size fits int32
		OffsetValue: offset,
	})
	if err != nil {
		return nil, false, postgres.PgxErrorToHTTPError(err)
	}

	page, err := userBookListFromRows(rows, func(r sqlc.SearchLibraryRow) (
		sqlc.BooksUserBook, sqlc.BooksBook,
	) {
		return r.BooksUserBook, r.BooksBook
	})
	if err != nil {
		return nil, false, postgres.PgxErrorToHTTPError(err)
	}
	result, hasMorePage := pagination.Split(page, safeLimit)
	return result, hasMorePage, nil
}

// FindUserBookByISBN13 finds the user's library entry for an ISBN13.
func (repo *BooksRepository) FindUserBookByISBN13(
	ctx context.Context,
	userID string,
	isbn13 string,
) (*domain.UserBook, error) {
	row, err := sqlc.New(repo.db).FindUserBookByISBN13(
		ctx,
		sqlc.FindUserBookByISBN13Params{UserID: userID, Isbn13: &isbn13},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	ub, err := userBookFromModels(row.BooksUserBook, row.BooksBook)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &ub, nil
}

// FindUserBookByTitleAndAuthor matches title and at least one author exactly,
// case-insensitively.
func (repo *BooksRepository) FindUserBookByTitleAndAuthor(
	ctx context.Context,
	userID string,
	title string,
	author string,
) (*domain.UserBook, error) {
	row, err := sqlc.New(repo.db).FindUserBookByTitleAndAuthor(
		ctx,
		sqlc.FindUserBookByTitleAndAuthorParams{
			UserID: userID, Title: title, Author: author,
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	ub, err := userBookFromModels(row.BooksUserBook, row.BooksBook)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &ub, nil
}

// DeleteUserBook removes a single user_book row, never the shared catalog row.
func (repo *BooksRepository) DeleteUserBook(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) error {
	err := sqlc.New(repo.db).DeleteUserBook(
		ctx,
		sqlc.DeleteUserBookParams{UserID: userID, BookID: bookID},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// UpdateTags replaces a user_book's tags. koboSync must be true when the tags
// include kobo-sync so kobo_sync_enabled_at is set or preserved; false clears
// it so a re-enable gets a fresh timestamp.
func (repo *BooksRepository) UpdateTags(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	tags []string,
	koboSync bool,
) error {
	err := sqlc.New(repo.db).UpdateTags(ctx, sqlc.UpdateTagsParams{
		UserID:   userID,
		BookID:   bookID,
		Tags:     tags,
		KoboSync: koboSync,
	})
	return postgres.PgxErrorToHTTPError(err)
}

// UpdateFinishedAt replaces finished_at outright (no COALESCE) so removing a
// date works.
func (repo *BooksRepository) UpdateFinishedAt(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	finishedAt []time.Time,
) error {
	err := sqlc.New(repo.db).UpdateFinishedAt(ctx, sqlc.UpdateFinishedAtParams{
		UserID: userID, BookID: bookID, FinishedAt: finishedAt,
	})
	return postgres.PgxErrorToHTTPError(err)
}

// ListKoboSyncBooks returns the user's kobo-sync books with a ready KEPUB.
func (repo *BooksRepository) ListKoboSyncBooks(
	ctx context.Context,
	userID string,
) ([]domain.KoboSyncBook, error) {
	rows, err := sqlc.New(repo.db).ListKoboSyncBooks(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.KoboSyncBook
	for _, row := range rows {
		out = append(out, domain.KoboSyncBook{
			BookID:                     row.ID,
			Title:                      row.Title,
			Authors:                    row.Authors,
			StorageKey:                 row.StorageKey,
			Size:                       row.SizeBytes,
			KoboSyncEnabledAt:          row.KoboSyncEnabledAt,
			ConverterVersion:           row.ConverterVersion,
			LastSyncedConverterVersion: int16PtrFromPg(row.KoboLastSyncedConverterVersion),
			LastSyncedCoverImageID:     row.KoboLastSyncedCoverImageID,
		})
	}
	return out, nil
}

// UpdateKoboLastSynced records the converter version and CoverImageId last
// sent to the device.
func (repo *BooksRepository) UpdateKoboLastSynced(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	converterVersion int16,
	coverImageID string,
) error {
	err := sqlc.New(repo.db).UpdateKoboLastSynced(
		ctx,
		sqlc.UpdateKoboLastSyncedParams{
			UserID:           userID,
			BookID:           bookID,
			ConverterVersion: pgInt16(converterVersion),
			CoverImageID:     &coverImageID,
		},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// UpsertKoboRemoval tombstones bookID for removal on the next Kobo sync.
func (repo *BooksRepository) UpsertKoboRemoval(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) error {
	err := sqlc.New(repo.db).UpsertKoboRemoval(
		ctx,
		sqlc.UpsertKoboRemovalParams{UserID: userID, BookID: bookID},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// DeleteKoboRemoval clears a book's removal tombstone.
func (repo *BooksRepository) DeleteKoboRemoval(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) error {
	err := sqlc.New(repo.db).DeleteKoboRemoval(
		ctx,
		sqlc.DeleteKoboRemovalParams{UserID: userID, BookID: bookID},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// ListKoboRemovals returns books tombstoned for removal from the user's Kobo.
func (repo *BooksRepository) ListKoboRemovals(
	ctx context.Context,
	userID string,
) ([]domain.KoboRemoval, error) {
	rows, err := sqlc.New(repo.db).ListKoboRemovals(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.KoboRemoval
	for _, row := range rows {
		out = append(out, domain.KoboRemoval{
			BookID: row.BookID, RemovedAt: row.RemovedAt,
		})
	}
	return out, nil
}

// ListBooksWithISBN13 returns all catalog books with a non-null ISBN13.
func (repo *BooksRepository) ListBooksWithISBN13(
	ctx context.Context,
) ([]domain.Book, error) {
	rows, err := sqlc.New(repo.db).ListBooksWithISBN13(ctx)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return bookListFromRows(rows, func(r sqlc.ListBooksWithISBN13Row) sqlc.BooksBook {
		return r.BooksBook
	}), nil
}

// RefreshBookExternalData writes one source's fields as-is, blanking whatever
// it doesn't supply. isbn13 is never blanked and only written when no other
// book holds it, so a fuzzy match can't attach a conflicting ISBN.
func (repo *BooksRepository) RefreshBookExternalData(
	ctx context.Context,
	bookID uuid.UUID,
	coverURL string,
	description string,
	pageCount int,
	isbn13 string,
	title string,
	authors []string,
	metadataSource string,
) error {
	err := sqlc.New(repo.db).RefreshBookExternalData(
		ctx,
		sqlc.RefreshBookExternalDataParams{
			BookID:         bookID,
			CoverUrl:       coverURL,
			Description:    description,
			PageCount:      pageCount,
			Isbn13:         isbn13,
			Title:          title,
			Authors:        authors,
			MetadataSource: metadataSource,
		},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// UpdateResyncScanStatus records per-source found flags; a nil flag leaves the
// column unchanged (COALESCE).
func (repo *BooksRepository) UpdateResyncScanStatus(
	ctx context.Context,
	bookID uuid.UUID,
	uniCatFound *bool,
	hardcoverFound *bool,
) error {
	err := sqlc.New(repo.db).UpdateResyncScanStatus(
		ctx,
		sqlc.UpdateResyncScanStatusParams{
			BookID:         bookID,
			UnicatFound:    pgBool(uniCatFound),
			HardcoverFound: pgBool(hardcoverFound),
		},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// ListCatalogBooks orders catalog books least-covered first, then title, so an
// interrupted or rate-limited resync spends its budget where it's needed.
func (repo *BooksRepository) ListCatalogBooks(
	ctx context.Context,
) ([]domain.Book, error) {
	rows, err := sqlc.New(repo.db).ListCatalogBooks(ctx)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return bookListFromRows(rows, func(r sqlc.ListCatalogBooksRow) sqlc.BooksBook {
		return r.BooksBook
	}), nil
}

// exactSourceFlags validates the exact-sources filter and reports which of the
// two sources the caller wants found.
func exactSourceFlags(sources []string) (bool, bool, error) {
	if len(sources) == 0 {
		return false, false, domain.ErrUnknownSources
	}

	var unicat, hardcover bool
	for _, s := range sources {
		switch s {
		case "unicat":
			unicat = true
		case "hardcover":
			hardcover = true
		default:
			return false, false, domain.ErrUnknownSources
		}
	}
	return unicat, hardcover, nil
}

// ListBooksInExactSources returns books found by exactly the given sources,
// ordered by title.
func (repo *BooksRepository) ListBooksInExactSources(
	ctx context.Context,
	sources []string,
) ([]domain.Book, error) {
	unicat, hardcover, err := exactSourceFlags(sources)
	if err != nil {
		return nil, err
	}

	rows, err := sqlc.New(repo.db).ListBooksInExactSources(
		ctx,
		sqlc.ListBooksInExactSourcesParams{
			Unicat: unicat, Hardcover: hardcover,
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return bookListFromRows(rows, func(r sqlc.ListBooksInExactSourcesRow) sqlc.BooksBook {
		return r.BooksBook
	}), nil
}

// GetCatalogWithUserOverlay returns every catalog book as a UserBook, with the
// user's own values where they have it in their library.
func (repo *BooksRepository) GetCatalogWithUserOverlay(
	ctx context.Context,
	userID string,
) ([]domain.UserBook, error) {
	rows, err := sqlc.New(repo.db).GetCatalogWithUserOverlay(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	var out []domain.UserBook
	for _, r := range rows {
		ub := domain.UserBook{ //nolint:exhaustruct // optional fields left zero
			ID:                r.UserBookID,
			UserID:            r.UserBookUserID,
			BookID:            r.BookID,
			Status:            r.UserBookStatus,
			Tags:              r.UserBookTags,
			ShelfPositions:    map[string]int{},
			Rating:            int16PtrFromPg(r.UserBookRating),
			FinishedAt:        r.UserBookFinishedAt,
			ProgressMode:      r.UserBookProgressMode,
			CurrentPage:       int(r.UserBookCurrentPage),
			ProgressPercent:   int(r.UserBookProgressPercent),
			PhysicalPageCount: intPtrFromPg(r.UserBookPhysicalPageCount),
			AddedAt:           r.UserBookAddedAt,
			UpdatedAt:         r.UserBookUpdatedAt,
			Book: &domain.Book{ //nolint:exhaustruct // optional fields left zero
				ID:          r.BookRowID,
				Title:       r.Title,
				Authors:     r.Authors,
				ISBN13:      r.Isbn13,
				CoverURL:    r.CoverUrl,
				Description: r.Description,
				PageCount:   intPtrFromPg(r.PageCount),
				SourceURL:   r.SourceUrl,
				CreatedAt:   r.CreatedAt,
				UpdatedAt:   r.UpdatedAt,
				HasContent:  r.HasContent != nil && *r.HasContent,
				Series: toBookSeries(
					r.SeriesName,
					floatPtrFromPg(r.SeriesPosition),
					floatPtrFromPg(r.SeriesPositionEnd),
					intPtrFromPg(r.SeriesTotal),
				),
			},
		}
		if len(r.UserBookShelfPositions) > 0 {
			unmarshalErr := json.Unmarshal(
				r.UserBookShelfPositions, &ub.ShelfPositions,
			)
			if unmarshalErr != nil {
				return nil, postgres.PgxErrorToHTTPError(unmarshalErr)
			}
		}
		out = append(out, ub)
	}
	return out, nil
}

// ListUserBookOwners returns the distinct users owning any of the given books.
func (repo *BooksRepository) ListUserBookOwners(
	ctx context.Context,
	bookIDs []uuid.UUID,
) ([]string, error) {
	if len(bookIDs) == 0 {
		return nil, nil
	}

	strIDs := make([]string, len(bookIDs))
	for i, id := range bookIDs {
		strIDs[i] = id.String()
	}

	owners, err := sqlc.New(repo.db).ListUserBookOwners(ctx, strIDs)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	if len(owners) == 0 {
		return nil, nil
	}
	return owners, nil
}

// GetBooksByIDs returns the catalog books with the given IDs, ignoring missing ones.
func (repo *BooksRepository) GetBooksByIDs(
	ctx context.Context,
	ids []uuid.UUID,
) ([]domain.Book, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	// pgx has no encode plan for []uuid.UUID; pass strings and cast in SQL.
	strIDs := make([]string, len(ids))
	for i, id := range ids {
		strIDs[i] = id.String()
	}

	rows, err := sqlc.New(repo.db).GetBooksByIDs(ctx, strIDs)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return bookListFromRows(rows, func(r sqlc.GetBooksByIDsRow) sqlc.BooksBook {
		return r.BooksBook
	}), nil
}

// ListShelves returns every registered custom shelf, including empty ones.
func (repo *BooksRepository) ListShelves(
	ctx context.Context,
	userID string,
) ([]string, error) {
	names, err := sqlc.New(repo.db).ListShelves(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	if len(names) == 0 {
		return nil, nil
	}
	return names, nil
}

// EnsureShelf registers a custom shelf name so it persists with no books.
// Callers reject built-in statuses.
func (repo *BooksRepository) EnsureShelf(
	ctx context.Context,
	userID string,
	name string,
) error {
	err := sqlc.New(repo.db).EnsureShelf(
		ctx,
		sqlc.EnsureShelfParams{UserID: userID, Name: name},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// RenameShelf moves every book and the registry entry from oldName to newName,
// returning the rows affected. Callers reject built-in statuses.
func (repo *BooksRepository) RenameShelf(
	ctx context.Context,
	userID string,
	oldName string,
	newName string,
) (uint32, error) {
	q := sqlc.New(repo.db)
	affected, err := q.MoveShelfBooks(ctx, sqlc.MoveShelfBooksParams{
		UserID: userID, OldName: oldName, NewName: newName,
	})
	if err != nil {
		return 0, postgres.PgxErrorToHTTPError(err)
	}

	// Delete then insert rather than UPDATE: newName may already be registered,
	// which would violate the (user_id, name) key.
	err = q.RenameShelfRegistry(ctx, sqlc.RenameShelfRegistryParams{
		UserID: userID, OldName: oldName, NewName: newName,
	})
	if err != nil {
		return 0, postgres.PgxErrorToHTTPError(err)
	}

	//nolint:gosec // row count is safe for domain values
	return uint32(affected), nil
}

// DeleteShelf moves every book on oldName to targetName and unregisters
// oldName, returning the rows moved. Callers reject built-in statuses.
func (repo *BooksRepository) DeleteShelf(
	ctx context.Context,
	userID string,
	oldName string,
	targetName string,
) (uint32, error) {
	q := sqlc.New(repo.db)
	affected, err := q.MoveShelfBooks(ctx, sqlc.MoveShelfBooksParams{
		UserID: userID, OldName: oldName, NewName: targetName,
	})
	if err != nil {
		return 0, postgres.PgxErrorToHTTPError(err)
	}

	err = q.DeleteShelfRegistry(
		ctx,
		sqlc.DeleteShelfRegistryParams{UserID: userID, Name: oldName},
	)
	if err != nil {
		return 0, postgres.PgxErrorToHTTPError(err)
	}

	//nolint:gosec // row count is safe for domain values
	return uint32(affected), nil
}

// RenameTag renames a tag across the user's library, returning rows affected.
func (repo *BooksRepository) RenameTag(
	ctx context.Context,
	userID string,
	oldName string,
	newName string,
) (uint32, error) {
	affected, err := sqlc.New(repo.db).RenameTag(ctx, sqlc.RenameTagParams{
		UserID: userID, OldName: oldName, NewName: newName,
	})
	if err != nil {
		return 0, postgres.PgxErrorToHTTPError(err)
	}
	//nolint:gosec // row count is safe for domain values
	return uint32(affected), nil
}

// DeleteTag removes a tag across the user's library, returning rows affected.
func (repo *BooksRepository) DeleteTag(
	ctx context.Context,
	userID string,
	name string,
) (uint32, error) {
	affected, err := sqlc.New(repo.db).DeleteTag(ctx, sqlc.DeleteTagParams{
		UserID: userID, Name: name,
	})
	if err != nil {
		return 0, postgres.PgxErrorToHTTPError(err)
	}
	//nolint:gosec // row count is safe for domain values
	return uint32(affected), nil
}

// GetKoboSyncBook returns one book under ListKoboSyncBooks' criteria, or
// ErrResourceNotFound.
func (repo *BooksRepository) GetKoboSyncBook(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) (domain.KoboSyncBook, error) {
	row, err := sqlc.New(repo.db).GetKoboSyncBook(
		ctx,
		sqlc.GetKoboSyncBookParams{UserID: userID, BookID: bookID},
	)
	if err != nil {
		return domain.KoboSyncBook{}, postgres.PgxErrorToHTTPError(err)
	}
	return domain.KoboSyncBook{ //nolint:exhaustruct // not selected by this query
		BookID:                     row.ID,
		Title:                      row.Title,
		Authors:                    row.Authors,
		StorageKey:                 row.StorageKey,
		Size:                       row.SizeBytes,
		ConverterVersion:           row.ConverterVersion,
		LastSyncedConverterVersion: int16PtrFromPg(row.KoboLastSyncedConverterVersion),
		LastSyncedCoverImageID:     row.KoboLastSyncedCoverImageID,
	}, nil
}
