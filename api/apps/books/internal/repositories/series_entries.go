package repositories

import (
	"context"

	"tools.xdoubleu.com/apps/books/internal/models"
	"tools.xdoubleu.com/internal/kit/database"
	"tools.xdoubleu.com/internal/kit/database/postgres"
)

// AddSeriesEntry records a wanted series; an existing entry is kept as is.
func (repo *BooksRepository) AddSeriesEntry(
	ctx context.Context,
	userID string,
	name string,
) error {
	query := `
		INSERT INTO books.series_entries (user_id, name)
		VALUES ($1, $2)
		ON CONFLICT (user_id, name) DO NOTHING
	`
	_, err := repo.db.Exec(ctx, query, userID, name)
	return postgres.PgxErrorToHTTPError(err)
}

// DropSeries marks a series dropped, creating the entry when the user has
// none (a series in progress from the library).
func (repo *BooksRepository) DropSeries(
	ctx context.Context,
	userID string,
	name string,
) error {
	query := `
		INSERT INTO books.series_entries (user_id, name, dropped)
		VALUES ($1, $2, TRUE)
		ON CONFLICT (user_id, name) DO UPDATE SET dropped = TRUE
	`
	_, err := repo.db.Exec(ctx, query, userID, name)
	return postgres.PgxErrorToHTTPError(err)
}

// UndoDropSeries clears the dropped flag, or returns ErrResourceNotFound when
// the user has no entry for the series.
func (repo *BooksRepository) UndoDropSeries(
	ctx context.Context,
	userID string,
	name string,
) error {
	query := `
		UPDATE books.series_entries
		SET dropped = FALSE
		WHERE user_id = $1 AND name = $2
	`
	tag, err := repo.db.Exec(ctx, query, userID, name)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if tag.RowsAffected() == 0 {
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
	if notASeries {
		_, err := repo.db.Exec(ctx, `
			INSERT INTO books.series_entries (user_id, name, not_a_series)
			VALUES ($1, $2, TRUE)
			ON CONFLICT (user_id, name) DO UPDATE SET not_a_series = TRUE
		`, userID, name)
		return postgres.PgxErrorToHTTPError(err)
	}

	tag, err := repo.db.Exec(ctx, `
		UPDATE books.series_entries
		SET not_a_series = FALSE
		WHERE user_id = $1 AND name = $2
	`, userID, name)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if tag.RowsAffected() == 0 {
		return database.ErrResourceNotFound
	}
	_, err = repo.db.Exec(ctx, `
		DELETE FROM books.series_entries
		WHERE user_id = $1 AND name = $2 AND NOT dropped
	`, userID, name)
	return postgres.PgxErrorToHTTPError(err)
}

// ListSeriesEntries returns the user's entries by name.
func (repo *BooksRepository) ListSeriesEntries(
	ctx context.Context,
	userID string,
) ([]models.SeriesEntry, error) {
	rows, err := repo.db.Query(ctx, `
		SELECT name, dropped, not_a_series
		FROM books.series_entries
		WHERE user_id = $1
		ORDER BY name
	`, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	var out []models.SeriesEntry
	for rows.Next() {
		var e models.SeriesEntry
		if scanErr := rows.Scan(&e.Name, &e.Dropped, &e.NotASeries); scanErr != nil {
			return nil, postgres.PgxErrorToHTTPError(scanErr)
		}
		out = append(out, e)
	}
	return out, postgres.PgxErrorToHTTPError(rows.Err())
}

// ListStartedSeriesNames returns the series of the user's books that are read
// or being read, by name.
func (repo *BooksRepository) ListStartedSeriesNames(
	ctx context.Context,
	userID string,
) ([]string, error) {
	rows, err := repo.db.Query(ctx, `
		SELECT DISTINCT b.series_name
		FROM books.user_books ub
		JOIN books.books b ON b.id = ub.book_id
		WHERE ub.user_id = $1
		  AND b.series_name IS NOT NULL
		  AND ub.status IN ('read', 'currently-reading')
		ORDER BY b.series_name
	`, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var name string
		if scanErr := rows.Scan(&name); scanErr != nil {
			return nil, postgres.PgxErrorToHTTPError(scanErr)
		}
		out = append(out, name)
	}
	return out, postgres.PgxErrorToHTTPError(rows.Err())
}
