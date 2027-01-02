package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// SetBookSeries overwrites a book's series; nil clears it.
func (repo *BooksRepository) SetBookSeries(
	ctx context.Context,
	bookID uuid.UUID,
	series *domain.BookSeries,
) error {
	name, position, positionEnd, total := seriesColumns(series)
	totalCount, err := pgInt(total)
	if err != nil {
		return err
	}
	err = sqlc.New(repo.db).SetBookSeries(ctx, sqlc.SetBookSeriesParams{
		BookID:            bookID,
		SeriesName:        name,
		SeriesPosition:    pgFloat(position),
		SeriesTotal:       totalCount,
		SeriesPositionEnd: pgFloat(positionEnd),
	})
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
	counts := make([]int32, 0, len(totals))
	for name, total := range totals {
		names = append(names, name)
		counts = append(counts, int32(total)) //nolint:gosec // volume counts fit int32
	}
	err := sqlc.New(repo.db).SetSeriesTotals(
		ctx,
		sqlc.SetSeriesTotalsParams{Names: names, Totals: counts},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// ListUserBooksInSeriesNames returns the user's books in the named series,
// grouped by series name and ordered as ListUserBooksInSeries.
func (repo *BooksRepository) ListUserBooksInSeriesNames(
	ctx context.Context,
	userID string,
	names []string,
) (map[string][]domain.UserBook, error) {
	rows, err := sqlc.New(repo.db).ListUserBooksInSeriesNames(
		ctx,
		sqlc.ListUserBooksInSeriesNamesParams{UserID: userID, Names: names},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	books, err := userBookListFromRows(rows, func(r sqlc.ListUserBooksInSeriesNamesRow) (
		sqlc.BooksUserBook, sqlc.BooksBook,
	) {
		return r.BooksUserBook, r.BooksBook
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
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
	rows, err := sqlc.New(repo.db).ListUserBooksInSeries(
		ctx,
		sqlc.ListUserBooksInSeriesParams{UserID: userID, Name: &name},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return userBookListFromRows(rows, func(r sqlc.ListUserBooksInSeriesRow) (
		sqlc.BooksUserBook, sqlc.BooksBook,
	) {
		return r.BooksUserBook, r.BooksBook
	})
}

// seriesBackfillRow is one row of ApplySeriesBackfill's JSON payload.
type seriesBackfillRow struct {
	ID          uuid.UUID `json:"id"`
	Name        *string   `json:"name"`
	Position    *float64  `json:"position"`
	PositionEnd *float64  `json:"position_end"`
	Total       *int      `json:"total"`
}

// ApplySeriesBackfill stores the series found for books and marks every book in
// checked as looked up, in two statements however many books there are.
func (repo *BooksRepository) ApplySeriesBackfill(
	ctx context.Context,
	series map[uuid.UUID]*domain.BookSeries,
	checked []uuid.UUID,
) error {
	q := sqlc.New(repo.db)
	if len(series) > 0 {
		payload := make([]seriesBackfillRow, 0, len(series))
		for id, ser := range series {
			name, position, positionEnd, total := seriesColumns(ser)
			payload = append(payload, seriesBackfillRow{
				ID:          id,
				Name:        name,
				Position:    position,
				PositionEnd: positionEnd,
				Total:       total,
			})
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		if err = q.ApplySeriesBackfill(ctx, encoded); err != nil {
			return postgres.PgxErrorToHTTPError(err)
		}
	}
	if len(checked) == 0 {
		return nil
	}
	err := q.MarkSeriesChecked(ctx, checked)
	return postgres.PgxErrorToHTTPError(err)
}

// ListBooksForSeriesBackfill returns up to limit books with an ISBN, no series
// and no earlier Hardcover lookup, oldest first.
func (repo *BooksRepository) ListBooksForSeriesBackfill(
	ctx context.Context,
	limit int,
) ([]domain.Book, error) {
	rows, err := sqlc.New(repo.db).ListBooksForSeriesBackfill(
		ctx,
		int32(limit), //nolint:gosec // limit fits int32
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	var books []domain.Book
	for _, row := range rows {
		books = append(books, domain.Book{ //nolint:exhaustruct // partial query row
			ID: row.ID, ISBN13: row.Isbn13,
		})
	}
	return books, nil
}

// SetBookTitle overwrites a book's title.
func (repo *BooksRepository) SetBookTitle(
	ctx context.Context,
	bookID uuid.UUID,
	title string,
) error {
	err := sqlc.New(repo.db).SetBookTitle(
		ctx,
		sqlc.SetBookTitleParams{BookID: bookID, Title: title},
	)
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
	rows, err := sqlc.New(repo.db).ListBooksForWikidataSeries(
		ctx,
		sqlc.ListBooksForWikidataSeriesParams{
			StaleBefore: &staleBefore,
			LimitValue:  int32(limit), //nolint:gosec // limit fits int32
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	var books []domain.Book
	for _, row := range rows {
		books = append(books, domain.Book{ //nolint:exhaustruct // partial query row
			ID:      row.ID,
			Title:   row.Title,
			Authors: row.Authors,
			ISBN13:  row.Isbn13,
		})
	}
	return books, nil
}

// SetWikidataSeries stores the series Wikidata gave the book (nil for none)
// and marks it checked.
func (repo *BooksRepository) SetWikidataSeries(
	ctx context.Context,
	bookID uuid.UUID,
	series *domain.BookSeries,
) error {
	name, position, _, _ := seriesColumns(series)
	err := sqlc.New(repo.db).SetWikidataSeries(ctx, sqlc.SetWikidataSeriesParams{
		BookID:         bookID,
		SeriesName:     name,
		SeriesPosition: pgFloat(position),
	})
	return postgres.PgxErrorToHTTPError(err)
}

// ListSeriesSources returns the user's books that have a series in either
// source, with both sources' series, by title.
func (repo *BooksRepository) ListSeriesSources(
	ctx context.Context,
	userID string,
) ([]domain.SeriesSources, error) {
	rows, err := sqlc.New(repo.db).ListSeriesSources(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	var out []domain.SeriesSources
	for _, row := range rows {
		out = append(out, domain.SeriesSources{
			BookID:            row.ID,
			Title:             row.Title,
			Authors:           row.Authors,
			ISBN13:            row.Isbn13,
			HardcoverName:     row.SeriesName,
			HardcoverPosition: floatPtrFromPg(row.SeriesPosition),
			WikidataName:      row.WikidataSeriesName,
			WikidataPosition:  floatPtrFromPg(row.WikidataSeriesPosition),
			WikidataCheckedAt: row.WikidataCheckedAt,
		})
	}
	return out, nil
}

// GetSeriesSources returns one book's series from each source.
func (repo *BooksRepository) GetSeriesSources(
	ctx context.Context,
	bookID uuid.UUID,
) (*domain.SeriesSources, error) {
	row, err := sqlc.New(repo.db).GetSeriesSources(ctx, bookID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &domain.SeriesSources{
		BookID:            row.ID,
		Title:             row.Title,
		Authors:           row.Authors,
		ISBN13:            row.Isbn13,
		HardcoverName:     row.SeriesName,
		HardcoverPosition: floatPtrFromPg(row.SeriesPosition),
		WikidataName:      row.WikidataSeriesName,
		WikidataPosition:  floatPtrFromPg(row.WikidataSeriesPosition),
		WikidataCheckedAt: row.WikidataCheckedAt,
	}, nil
}
