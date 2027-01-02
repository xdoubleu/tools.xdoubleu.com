package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// KEPUBRequestsRepository is the queue the web role fills and the workers
// role drains.
type KEPUBRequestsRepository struct {
	db postgres.DB
}

// Enqueue records a pending conversion; an already pending one is kept.
func (r *KEPUBRequestsRepository) Enqueue(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) error {
	err := sqlc.New(r.db).EnqueueKEPUBConversion(
		ctx,
		sqlc.EnqueueKEPUBConversionParams{UserID: userID, BookID: bookID},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// ListOldest returns up to limit pending conversions, oldest first.
func (r *KEPUBRequestsRepository) ListOldest(
	ctx context.Context,
	limit int,
) ([]domain.KEPUBRequest, error) {
	rows, err := sqlc.New(r.db).ListOldestKEPUBConversions(
		ctx, int32(limit), //nolint:gosec // limit fits int32
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.KEPUBRequest
	for _, row := range rows {
		out = append(out, domain.KEPUBRequest{
			UserID: row.UserID,
			BookID: row.BookID,
		})
	}
	return out, nil
}

// Delete removes a conversion request once it has been attempted.
func (r *KEPUBRequestsRepository) Delete(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) error {
	err := sqlc.New(r.db).DeleteKEPUBConversion(
		ctx,
		sqlc.DeleteKEPUBConversionParams{UserID: userID, BookID: bookID},
	)
	return postgres.PgxErrorToHTTPError(err)
}
