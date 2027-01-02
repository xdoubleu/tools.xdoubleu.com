package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tools.xdoubleu.com/apps/trains/api/internal/domain"
	"tools.xdoubleu.com/apps/trains/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// SavedCommutesRepository accesses trains.saved_commutes; every method is
// scoped by user_id.
type SavedCommutesRepository struct {
	db postgres.DB
}

const uniqueViolationCode = "23505"

func savedCommuteFromRow(row sqlc.TrainsSavedCommute) domain.SavedCommute {
	//nolint:exhaustruct // Origin and Destination are set from the stop IDs below
	sc := domain.SavedCommute{
		ID:                row.ID,
		UserID:            row.UserID,
		Label:             row.Label,
		OriginStopID:      row.OriginStopID,
		DestinationStopID: row.DestinationStopID,
		Position:          int(row.Position),
		CreatedAt:         row.CreatedAt.Time,
		UpdatedAt:         row.UpdatedAt.Time,
	}
	sc.Origin.StopID = sc.OriginStopID
	sc.Destination.StopID = sc.DestinationStopID
	return sc
}

// ListByUser returns the user's saved commutes by position, then creation.
func (r *SavedCommutesRepository) ListByUser(
	ctx context.Context, userID string,
) ([]domain.SavedCommute, error) {
	rows, err := sqlc.New(r.db).ListSavedCommutes(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.SavedCommute, 0, len(rows))
	for _, row := range rows {
		out = append(out, savedCommuteFromRow(row))
	}
	return out, nil
}

// Create appends a saved commute; a duplicate pair returns
// database.ErrResourceConflict.
func (r *SavedCommutesRepository) Create(
	ctx context.Context, sc domain.SavedCommute,
) (domain.SavedCommute, error) {
	id, err := sqlc.New(r.db).InsertSavedCommute(ctx, sqlc.InsertSavedCommuteParams{
		UserID:            sc.UserID,
		Label:             sc.Label,
		OriginStopID:      sc.OriginStopID,
		DestinationStopID: sc.DestinationStopID,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode {
			return domain.SavedCommute{}, database.ErrResourceConflict
		}
		return domain.SavedCommute{}, err
	}
	return r.getByID(ctx, id, sc.UserID)
}

// Update changes label and position; returns database.ErrResourceNotFound if
// not owned by userID.
func (r *SavedCommutesRepository) Update(
	ctx context.Context, sc domain.SavedCommute,
) (domain.SavedCommute, error) {
	done, err := sqlc.New(r.db).UpdateSavedCommute(ctx, sqlc.UpdateSavedCommuteParams{
		ID:       sc.ID,
		UserID:   sc.UserID,
		Label:    sc.Label,
		Position: int32(sc.Position), //nolint:gosec // small non-negative count
	})
	if err != nil {
		return domain.SavedCommute{}, err
	}
	if done == 0 {
		return domain.SavedCommute{}, database.ErrResourceNotFound
	}
	return r.getByID(ctx, sc.ID, sc.UserID)
}

// Delete removes a commute; returns database.ErrResourceNotFound if missing
// or not owned.
func (r *SavedCommutesRepository) Delete(
	ctx context.Context, id uuid.UUID, userID string,
) error {
	done, err := sqlc.New(r.db).DeleteSavedCommute(ctx, sqlc.DeleteSavedCommuteParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		return err
	}
	if done == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

func (r *SavedCommutesRepository) getByID(
	ctx context.Context, id uuid.UUID, userID string,
) (domain.SavedCommute, error) {
	row, err := sqlc.New(r.db).GetSavedCommute(ctx, sqlc.GetSavedCommuteParams{
		ID:     id,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SavedCommute{}, database.ErrResourceNotFound
	}
	if err != nil {
		return domain.SavedCommute{}, err
	}
	return savedCommuteFromRow(row), nil
}
