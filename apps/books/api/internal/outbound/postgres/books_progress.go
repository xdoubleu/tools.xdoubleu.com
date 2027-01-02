package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// UpdateLibraryProgress records reader-reported percent progress on a user_book:
// switches it to percent mode with the given progress_percent, and promotes status
// to "currently-reading" when it was still "to-read" or "dropped" (any other
// status, e.g. already reading or read, is left unchanged). current_page is
// untouched — Kobo only reports a percent. Single atomic statement, no
// read-modify-write race, no other fields clobbered.
func (repo *BooksRepository) UpdateLibraryProgress(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	percent int,
) error {
	err := sqlc.New(repo.db).UpdateLibraryProgress(
		ctx,
		sqlc.UpdateLibraryProgressParams{
			UserID:        userID,
			BookID:        bookID,
			Percent:       int16(percent), //nolint:gosec // clamped percent fits int16
			Mode:          domain.ProgressModePercent,
			StatusToRead:  domain.StatusToRead,
			StatusDropped: domain.StatusDropped,
			StatusReading: domain.StatusReading,
		},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// UpdateProgress sets the reading-progress fields for a user_book. The caller is
// responsible for validating the mode and clamping the values.
func (repo *BooksRepository) UpdateProgress(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	mode string,
	currentPage int,
	progressPercent int,
) error {
	err := sqlc.New(repo.db).UpdateProgress(ctx, sqlc.UpdateProgressParams{
		UserID:          userID,
		BookID:          bookID,
		Mode:            mode,
		CurrentPage:     int32(currentPage),     //nolint:gosec // page fits int32
		ProgressPercent: int16(progressPercent), //nolint:gosec // percent fits int16
	})
	return postgres.PgxErrorToHTTPError(err)
}
