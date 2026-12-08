package repositories

import (
	"context"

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
