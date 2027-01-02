package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// ListKoboDeviceHeld returns, per book, the reading-state updated_at that
// deviceID last holds.
func (r *BookReadingStateRepository) ListKoboDeviceHeld(
	ctx context.Context,
	deviceID string,
) (map[uuid.UUID]time.Time, error) {
	id, err := uuid.Parse(deviceID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	rows, err := sqlc.New(r.db).ListKoboDeviceHeld(ctx, id)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	held := map[uuid.UUID]time.Time{}
	for _, row := range rows {
		held[row.BookID] = row.StateUpdatedAt
	}
	return held, nil
}

// MarkKoboDeviceHeld records that deviceID holds each book's state as of the
// matching updatedAt. A held timestamp never moves backwards.
func (r *BookReadingStateRepository) MarkKoboDeviceHeld(
	ctx context.Context,
	deviceID string,
	bookIDs []uuid.UUID,
	updatedAts []time.Time,
) error {
	id, err := uuid.Parse(deviceID)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	err = sqlc.New(r.db).MarkKoboDeviceHeld(ctx, sqlc.MarkKoboDeviceHeldParams{
		Column1: id,
		Column2: bookIDs,
		Column3: updatedAts,
	})
	return postgres.PgxErrorToHTTPError(err)
}
