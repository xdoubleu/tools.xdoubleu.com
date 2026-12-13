package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/internal/models"
	"tools.xdoubleu.com/internal/kit/database/postgres"
)

// SetBookSeries overwrites a book's series; nil clears it.
func (repo *BooksRepository) SetBookSeries(
	ctx context.Context,
	bookID uuid.UUID,
	series *models.BookSeries,
) error {
	query := `
		UPDATE books.books
		SET series_name     = $2,
		    series_position = $3,
		    series_total    = $4,
		    series_position_end = $5,
		    updated_at      = now()
		WHERE id = $1
	`
	name, position, positionEnd, total := seriesColumns(series)
	_, err := repo.db.Exec(ctx, query, bookID, name, position, total, positionEnd)
	return postgres.PgxErrorToHTTPError(err)
}

// SetSeriesTotal records a series' main-volume count on every book in it.
func (repo *BooksRepository) SetSeriesTotal(
	ctx context.Context,
	name string,
	total int,
) error {
	query := `
		UPDATE books.books
		SET series_total = $2
		WHERE series_name = $1
		  AND series_total IS DISTINCT FROM $2
	`
	_, err := repo.db.Exec(ctx, query, name, total)
	return postgres.PgxErrorToHTTPError(err)
}

// ListUserBooksInSeries returns the user's books in the named series, ordered
// by position (unpositioned last), then title.
func (repo *BooksRepository) ListUserBooksInSeries(
	ctx context.Context,
	userID string,
	name string,
) ([]models.UserBook, error) {
	query := `
		SELECT ` + userBookColumns + `
		FROM books.user_books ub
		JOIN books.books b ON b.id = ub.book_id
		WHERE ub.user_id = $1 AND b.series_name = $2
		ORDER BY b.series_position NULLS LAST, b.title
	`
	return repo.queryUserBooks(ctx, query, userID, name)
}

// ListBooksForSeriesBackfill returns up to limit books with an ISBN, no series
// and no earlier Hardcover lookup, oldest first.
func (repo *BooksRepository) ListBooksForSeriesBackfill(
	ctx context.Context,
	limit int,
) ([]models.Book, error) {
	query := `
		SELECT id, isbn13
		FROM books.books
		WHERE series_name IS NULL
		  AND series_checked_at IS NULL
		  AND isbn13 IS NOT NULL AND isbn13 <> ''
		ORDER BY created_at
		LIMIT $1
	`
	rows, err := repo.db.Query(ctx, query, limit)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	var books []models.Book
	for rows.Next() {
		var book models.Book
		if err = rows.Scan(&book.ID, &book.ISBN13); err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		books = append(books, book)
	}
	return books, postgres.PgxErrorToHTTPError(rows.Err())
}

// MarkSeriesChecked records that Hardcover was asked about the book's series.
func (repo *BooksRepository) MarkSeriesChecked(
	ctx context.Context,
	bookID uuid.UUID,
) error {
	_, err := repo.db.Exec(ctx,
		`UPDATE books.books SET series_checked_at = now() WHERE id = $1`, bookID)
	return postgres.PgxErrorToHTTPError(err)
}

// SetBookTitle overwrites a book's title.
func (repo *BooksRepository) SetBookTitle(
	ctx context.Context,
	bookID uuid.UUID,
	title string,
) error {
	_, err := repo.db.Exec(ctx,
		`UPDATE books.books SET title = $2, updated_at = now() WHERE id = $1`,
		bookID, title)
	return postgres.PgxErrorToHTTPError(err)
}

// ListBooksForWikidataSeries returns up to limit books never looked up on
// Wikidata, or last looked up before staleBefore, oldest check first. Books
// keep their ISBN-13 and title and author for the title fallback.
func (repo *BooksRepository) ListBooksForWikidataSeries(
	ctx context.Context,
	staleBefore time.Time,
	limit int,
) ([]models.Book, error) {
	rows, err := repo.db.Query(ctx, `
		SELECT id, title, authors, isbn13
		FROM books.books
		WHERE wikidata_checked_at IS NULL OR wikidata_checked_at < $1
		ORDER BY wikidata_checked_at NULLS FIRST, created_at
		LIMIT $2
	`, staleBefore, limit)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	var books []models.Book
	for rows.Next() {
		var book models.Book
		if err = rows.Scan(&book.ID, &book.Title, &book.Authors, &book.ISBN13); err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		books = append(books, book)
	}
	return books, postgres.PgxErrorToHTTPError(rows.Err())
}

// SetWikidataSeries stores the series Wikidata gave the book (nil for none)
// and marks it checked.
func (repo *BooksRepository) SetWikidataSeries(
	ctx context.Context,
	bookID uuid.UUID,
	series *models.BookSeries,
) error {
	name, position, _, _ := seriesColumns(series)
	_, err := repo.db.Exec(ctx, `
		UPDATE books.books
		SET wikidata_series_name = $2,
		    wikidata_series_position = $3,
		    wikidata_checked_at = now()
		WHERE id = $1
	`, bookID, name, position)
	return postgres.PgxErrorToHTTPError(err)
}

// ListSeriesSources returns the user's books that have a series in either
// source, with both sources' series, by title.
func (repo *BooksRepository) ListSeriesSources(
	ctx context.Context,
	userID string,
) ([]models.SeriesSources, error) {
	rows, err := repo.db.Query(ctx, `
		SELECT b.id, b.title, b.authors, b.isbn13, b.series_name, b.series_position,
		       b.wikidata_series_name, b.wikidata_series_position, b.wikidata_checked_at
		FROM books.user_books ub
		JOIN books.books b ON b.id = ub.book_id
		WHERE ub.user_id = $1
		ORDER BY b.title
	`, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	var out []models.SeriesSources
	for rows.Next() {
		var s models.SeriesSources
		if err = rows.Scan(
			&s.BookID, &s.Title, &s.Authors, &s.ISBN13,
			&s.HardcoverName, &s.HardcoverPosition,
			&s.WikidataName, &s.WikidataPosition, &s.WikidataCheckedAt,
		); err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		out = append(out, s)
	}
	return out, postgres.PgxErrorToHTTPError(rows.Err())
}
