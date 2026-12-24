package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/internal/kit/database/postgres"
)

// SetBookSeries overwrites a book's series; nil clears it.
func (repo *BooksRepository) SetBookSeries(
	ctx context.Context,
	bookID uuid.UUID,
	series *domain.BookSeries,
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

// SetSeriesTotals records each named series' main-volume count on every book in
// it, in one statement.
func (repo *BooksRepository) SetSeriesTotals(
	ctx context.Context,
	totals map[string]int,
) error {
	if len(totals) == 0 {
		return nil
	}
	names := make([]string, 0, len(totals))
	counts := make([]int, 0, len(totals))
	for name, total := range totals {
		names = append(names, name)
		counts = append(counts, total)
	}
	_, err := repo.db.Exec(ctx, `
		UPDATE books.books b
		SET series_total = t.total
		FROM unnest($1::text[], $2::int[]) AS t(name, total)
		WHERE b.series_name = t.name
		  AND b.series_total IS DISTINCT FROM t.total
	`, names, counts)
	return postgres.PgxErrorToHTTPError(err)
}

// ListUserBooksInSeriesNames returns the user's books in the named series,
// grouped by series name and ordered as ListUserBooksInSeries.
func (repo *BooksRepository) ListUserBooksInSeriesNames(
	ctx context.Context,
	userID string,
	names []string,
) (map[string][]domain.UserBook, error) {
	query := `
		SELECT ` + userBookColumns + `
		FROM books.user_books ub
		JOIN books.books b ON b.id = ub.book_id
		WHERE ub.user_id = $1 AND b.series_name = ANY($2)
		ORDER BY b.series_position NULLS LAST, b.title
	`
	books, err := repo.queryUserBooks(ctx, query, userID, names)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]domain.UserBook, len(names))
	for _, ub := range books {
		name := ub.Book.Series.Name
		out[name] = append(out[name], ub)
	}
	return out, nil
}

// ListUserBooksInSeries returns the user's books in the named series, ordered
// by position (unpositioned last), then title.
func (repo *BooksRepository) ListUserBooksInSeries(
	ctx context.Context,
	userID string,
	name string,
) ([]domain.UserBook, error) {
	query := `
		SELECT ` + userBookColumns + `
		FROM books.user_books ub
		JOIN books.books b ON b.id = ub.book_id
		WHERE ub.user_id = $1 AND b.series_name = $2
		ORDER BY b.series_position NULLS LAST, b.title
	`
	return repo.queryUserBooks(ctx, query, userID, name)
}

// ApplySeriesBackfill stores the series found for books and marks every book in
// checked as looked up, in two statements however many books there are.
func (repo *BooksRepository) ApplySeriesBackfill(
	ctx context.Context,
	series map[uuid.UUID]*domain.BookSeries,
	checked []uuid.UUID,
) error {
	if len(series) > 0 {
		ids := make([]uuid.UUID, 0, len(series))
		names := make([]*string, 0, len(series))
		positions := make([]*float64, 0, len(series))
		ends := make([]*float64, 0, len(series))
		totals := make([]*int, 0, len(series))
		for id, ser := range series {
			name, position, positionEnd, total := seriesColumns(ser)
			ids = append(ids, id)
			names = append(names, name)
			positions = append(positions, position)
			ends = append(ends, positionEnd)
			totals = append(totals, total)
		}
		_, err := repo.db.Exec(ctx, `
			UPDATE books.books b
			SET series_name         = t.name,
			    series_position     = t.position,
			    series_total        = t.total,
			    series_position_end = t.position_end,
			    updated_at          = now()
			FROM unnest($1::uuid[], $2::text[], $3::float8[], $4::float8[], $5::int[])
			     AS t(id, name, position, position_end, total)
			WHERE b.id = t.id
		`, ids, names, positions, ends, totals)
		if err != nil {
			return postgres.PgxErrorToHTTPError(err)
		}
	}
	if len(checked) == 0 {
		return nil
	}
	_, err := repo.db.Exec(ctx,
		`UPDATE books.books SET series_checked_at = now() WHERE id = ANY($1)`, checked)
	return postgres.PgxErrorToHTTPError(err)
}

// ListBooksForSeriesBackfill returns up to limit books with an ISBN, no series
// and no earlier Hardcover lookup, oldest first.
func (repo *BooksRepository) ListBooksForSeriesBackfill(
	ctx context.Context,
	limit int,
) ([]domain.Book, error) {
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

	var books []domain.Book
	for rows.Next() {
		var book domain.Book
		if err = rows.Scan(&book.ID, &book.ISBN13); err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		books = append(books, book)
	}
	return books, postgres.PgxErrorToHTTPError(rows.Err())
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
) ([]domain.Book, error) {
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

	var books []domain.Book
	for rows.Next() {
		var book domain.Book
		if err = rows.Scan(
			&book.ID,
			&book.Title,
			&book.Authors,
			&book.ISBN13,
		); err != nil {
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
	series *domain.BookSeries,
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
) ([]domain.SeriesSources, error) {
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

	var out []domain.SeriesSources
	for rows.Next() {
		var s domain.SeriesSources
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

// GetSeriesSources returns one book's series from each source.
func (repo *BooksRepository) GetSeriesSources(
	ctx context.Context,
	bookID uuid.UUID,
) (*domain.SeriesSources, error) {
	var s domain.SeriesSources
	err := repo.db.QueryRow(ctx, `
		SELECT id, title, authors, isbn13, series_name, series_position,
		       wikidata_series_name, wikidata_series_position, wikidata_checked_at
		FROM books.books
		WHERE id = $1
	`, bookID).Scan(
		&s.BookID, &s.Title, &s.Authors, &s.ISBN13,
		&s.HardcoverName, &s.HardcoverPosition,
		&s.WikidataName, &s.WikidataPosition, &s.WikidataCheckedAt,
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &s, nil
}
