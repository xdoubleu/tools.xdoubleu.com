package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

type BookReadingStateRepository struct {
	db postgres.DB
}

func (r *BookReadingStateRepository) Upsert(
	ctx context.Context,
	state domain.BookReadingState,
) error {
	_, err := r.UpsertIfNewer(ctx, state)
	return err
}

// UpsertIfNewer stores state and returns its updated_at, or nil when the
// stored row was read more recently. ReadAt is clamped to now(); a nil ReadAt
// means now() and always applies. A row without read_at compares by
// updated_at.
func (r *BookReadingStateRepository) UpsertIfNewer(
	ctx context.Context,
	state domain.BookReadingState,
) (*time.Time, error) {
	var koboJSON, posJSON []byte
	var err error
	if state.KoboLocation != nil {
		koboJSON, err = json.Marshal(state.KoboLocation)
		if err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
	}
	if state.Position != nil {
		posJSON, err = json.Marshal(state.Position)
		if err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
	}

	updatedAt, err := sqlc.New(r.db).UpsertBookReadingState(
		ctx,
		sqlc.UpsertBookReadingStateParams{
			UserID:       state.UserID,
			BookID:       state.BookID,
			Source:       state.Source,
			Percent:      int16(state.Percent), //nolint:gosec // percent fits int16
			Location:     state.Location,
			KoboLocation: koboJSON,
			Position:     posJSON,
			ReadAt:       state.ReadAt,
		},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // nil time means the write was older
	}
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &updatedAt, nil
}

// SetPositionForKoboLocation sets position on the row still holding loc and
// no position. updated_at is left alone: devices already hold this state.
func (r *BookReadingStateRepository) SetPositionForKoboLocation(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	loc domain.KoboLocation,
	pos domain.ReadingPosition,
) error {
	locJSON, err := json.Marshal(loc)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	posJSON, err := json.Marshal(pos)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	err = sqlc.New(r.db).SetReadingPositionForKoboLocation(
		ctx,
		sqlc.SetReadingPositionForKoboLocationParams{
			UserID:       userID,
			BookID:       bookID,
			KoboLocation: locJSON,
			Position:     posJSON,
		},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// SetPhysicalPosition sets position and percent on the physical row stored
// at updatedAt that has none yet; the update bumps updated_at, so devices
// get it again.
func (r *BookReadingStateRepository) SetPhysicalPosition(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	updatedAt time.Time,
	pos domain.ReadingPosition,
	percent int,
) error {
	posJSON, err := json.Marshal(pos)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	err = sqlc.New(r.db).SetPhysicalReadingPosition(
		ctx,
		sqlc.SetPhysicalReadingPositionParams{
			UserID:         userID,
			BookID:         bookID,
			UpdatedAt:      updatedAt,
			Position:       posJSON,
			Percent:        int16(percent), //nolint:gosec // percent fits int16
			PhysicalSource: domain.ReadingSourcePhysical,
		},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// ClearKoboLocation drops the Kobo bookmark of the row still holding loc,
// keeping its position.
func (r *BookReadingStateRepository) ClearKoboLocation(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	loc domain.KoboLocation,
) error {
	locJSON, err := json.Marshal(loc)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	err = sqlc.New(r.db).ClearReadingKoboLocation(
		ctx,
		sqlc.ClearReadingKoboLocationParams{
			UserID: userID, BookID: bookID, KoboLocation: locJSON,
		},
	)
	return postgres.PgxErrorToHTTPError(err)
}

func (r *BookReadingStateRepository) Get(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) (*domain.BookReadingState, error) {
	row, err := sqlc.New(r.db).GetBookReadingState(
		ctx,
		sqlc.GetBookReadingStateParams{UserID: userID, BookID: bookID},
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, database.ErrResourceNotFound
		}
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	state, err := readingStateFromModel(row.BooksBookReadingState)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return state, nil
}

// ListByUser returns all reading states for the given user, keyed by book ID.
func (r *BookReadingStateRepository) ListByUser(
	ctx context.Context,
	userID string,
) ([]domain.BookReadingState, error) {
	rows, err := sqlc.New(r.db).ListBookReadingStatesByUser(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	var states []domain.BookReadingState
	for _, row := range rows {
		state, scanErr := readingStateFromModel(row.BooksBookReadingState)
		if scanErr != nil {
			return nil, postgres.PgxErrorToHTTPError(scanErr)
		}
		states = append(states, *state)
	}
	return states, nil
}

// DeleteByBook removes the reading state for a single book owned by userID.
func (r *BookReadingStateRepository) DeleteByBook(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) error {
	err := sqlc.New(r.db).DeleteBookReadingState(
		ctx,
		sqlc.DeleteBookReadingStateParams{UserID: userID, BookID: bookID},
	)
	return postgres.PgxErrorToHTTPError(err)
}
