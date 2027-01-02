package postgres

import (
	"context"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// AddSeriesEntry records a wanted series; an existing entry is kept as is.
func (repo *BooksRepository) AddSeriesEntry(
	ctx context.Context,
	userID string,
	name string,
) error {
	err := sqlc.New(repo.db).AddSeriesEntry(
		ctx,
		sqlc.AddSeriesEntryParams{UserID: userID, Name: name},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// DropSeries marks a series dropped, creating the entry when the user has
// none (a series in progress from the library).
func (repo *BooksRepository) DropSeries(
	ctx context.Context,
	userID string,
	name string,
) error {
	err := sqlc.New(repo.db).DropSeries(
		ctx,
		sqlc.DropSeriesParams{UserID: userID, Name: name},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// UndoDropSeries clears the dropped flag, or returns ErrResourceNotFound when
// the user has no entry for the series.
func (repo *BooksRepository) UndoDropSeries(
	ctx context.Context,
	userID string,
	name string,
) error {
	affected, err := sqlc.New(repo.db).UndoDropSeries(
		ctx,
		sqlc.UndoDropSeriesParams{UserID: userID, Name: name},
	)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if affected == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// SetSeriesNotASeries sets the not-a-series flag, creating the entry when the
// user has none. Clearing it removes an entry that is not dropped, so the
// series returns to what the user's books make of it, and returns
// ErrResourceNotFound when there is no entry.
func (repo *BooksRepository) SetSeriesNotASeries(
	ctx context.Context,
	userID string,
	name string,
	notASeries bool,
) error {
	q := sqlc.New(repo.db)
	if notASeries {
		err := q.SetSeriesNotASeries(
			ctx,
			sqlc.SetSeriesNotASeriesParams{UserID: userID, Name: name},
		)
		return postgres.PgxErrorToHTTPError(err)
	}

	affected, err := q.ClearSeriesNotASeries(
		ctx,
		sqlc.ClearSeriesNotASeriesParams{UserID: userID, Name: name},
	)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if affected == 0 {
		return database.ErrResourceNotFound
	}
	err = q.DeleteClearedSeriesEntry(
		ctx,
		sqlc.DeleteClearedSeriesEntryParams{UserID: userID, Name: name},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// ListSeriesEntries returns the user's entries by name.
func (repo *BooksRepository) ListSeriesEntries(
	ctx context.Context,
	userID string,
) ([]domain.SeriesEntry, error) {
	rows, err := sqlc.New(repo.db).ListSeriesEntries(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	var out []domain.SeriesEntry
	for _, row := range rows {
		out = append(out, domain.SeriesEntry{
			Name:       row.Name,
			Dropped:    row.Dropped,
			NotASeries: row.NotASeries,
		})
	}
	return out, nil
}

// ListStartedSeriesNames returns the series of the user's books that are read
// or being read, by name.
func (repo *BooksRepository) ListStartedSeriesNames(
	ctx context.Context,
	userID string,
) ([]string, error) {
	rows, err := sqlc.New(repo.db).ListStartedSeriesNames(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	var out []string
	for _, name := range rows {
		if name != nil {
			out = append(out, *name)
		}
	}
	return out, nil
}
