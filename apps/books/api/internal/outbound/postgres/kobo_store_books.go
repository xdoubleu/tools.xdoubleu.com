package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// UpsertKoboStoreBook records a store book; a nil Owned keeps the stored one.
func (repo *BooksRepository) UpsertKoboStoreBook(
	ctx context.Context,
	userID string,
	sb domain.KoboStoreBook,
) error {
	authors := sb.Authors
	if authors == nil {
		authors = []string{}
	}
	var owned pgtype.Bool
	if sb.Owned != nil {
		owned = pgtype.Bool{Bool: *sb.Owned, Valid: true}
	}
	err := sqlc.New(repo.db).UpsertKoboStoreBook(
		ctx, sqlc.UpsertKoboStoreBookParams{
			UserID:        userID,
			EntitlementID: sb.EntitlementID,
			Isbn13:        sb.ISBN13,
			Title:         sb.Title,
			Authors:       authors,
			Owned:         owned,
		},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// GetKoboStoreBook returns a recorded store book, or ErrResourceNotFound.
func (repo *BooksRepository) GetKoboStoreBook(
	ctx context.Context,
	userID string,
	entitlementID string,
) (*domain.KoboStoreBook, error) {
	row, err := sqlc.New(repo.db).GetKoboStoreBook(
		ctx, sqlc.GetKoboStoreBookParams{
			UserID: userID, EntitlementID: entitlementID,
		},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, database.ErrResourceNotFound
	}
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	owned := row.Owned
	return &domain.KoboStoreBook{
		EntitlementID: row.EntitlementID,
		ISBN13:        row.Isbn13,
		Title:         row.Title,
		Authors:       row.Authors,
		Owned:         &owned,
	}, nil
}

// RecordKoboStoreOutcome stores a store book's last mirrored reading and its
// outcome.
func (repo *BooksRepository) RecordKoboStoreOutcome(
	ctx context.Context,
	userID string,
	reading domain.KoboStoreReading,
	outcome domain.KoboStoreOutcome,
) error {
	err := sqlc.New(repo.db).RecordKoboStoreOutcome(
		ctx, sqlc.RecordKoboStoreOutcomeParams{
			UserID:        userID,
			EntitlementID: reading.EntitlementID,
			LastPercent: pgtype.Int4{
				Int32: int32(reading.Percent), //nolint:gosec // percent fits int32
				Valid: true,
			},
			LastReadAt:  reading.ReadAt,
			LastOutcome: string(outcome),
		},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// ListKoboStoreBooks returns the user's recorded store books, most recently
// mirrored or updated first. Match is left nil.
func (repo *BooksRepository) ListKoboStoreBooks(
	ctx context.Context,
	userID string,
) ([]domain.KoboStoreBookStatus, error) {
	rows, err := sqlc.New(repo.db).ListKoboStoreBooks(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.KoboStoreBookStatus
	for _, row := range rows {
		var lastPercent *int
		if row.LastPercent.Valid {
			v := int(row.LastPercent.Int32)
			lastPercent = &v
		}
		owned := row.Owned
		out = append(out, domain.KoboStoreBookStatus{
			KoboStoreBook: domain.KoboStoreBook{
				EntitlementID: row.EntitlementID,
				ISBN13:        row.Isbn13,
				Title:         row.Title,
				Authors:       row.Authors,
				Owned:         &owned,
			},
			LastPercent:    lastPercent,
			LastReadAt:     row.LastReadAt,
			LastOutcome:    domain.KoboStoreOutcome(row.LastOutcome),
			LastMirroredAt: row.LastMirroredAt,
			UpdatedAt:      row.UpdatedAt,
			Match:          nil,
		})
	}
	return out, nil
}
