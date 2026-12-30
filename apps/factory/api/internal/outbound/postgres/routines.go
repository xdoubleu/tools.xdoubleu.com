package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/apps/factory/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

type RoutinesRepository struct {
	db postgres.DB
}

func routineFromRow(row sqlc.FactoryRoutine) domain.Routine {
	return domain.Routine{
		Name:            row.Name,
		RepoID:          row.RepoID,
		Enabled:         row.Enabled,
		IntervalMinutes: int(row.IntervalMinutes),
		CreatedAt:       row.CreatedAt.Time,
		UpdatedBy:       row.UpdatedBy,
		LastJob:         nil,
	}
}

func routineFromRowPtr(row sqlc.FactoryRoutine, err error) (*domain.Routine, error) {
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	routine := routineFromRow(row)
	return &routine, nil
}

// List returns every routine by repo and name.
func (r *RoutinesRepository) List(ctx context.Context) ([]domain.Routine, error) {
	rows, err := sqlc.New(r.db).ListRoutines(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Routine, 0, len(rows))
	for _, row := range rows {
		out = append(out, routineFromRow(row))
	}
	return out, nil
}

// Get returns one routine of a repo; an unknown one is not found.
func (r *RoutinesRepository) Get(
	ctx context.Context,
	repoID uuid.UUID,
	name string,
) (*domain.Routine, error) {
	row, err := sqlc.New(r.db).GetRoutine(ctx, sqlc.GetRoutineParams{
		RepoID: repoID,
		Name:   name,
	})
	return routineFromRowPtr(row, err)
}

// Save creates a routine of a repo or changes its flag and interval.
func (r *RoutinesRepository) Save(
	ctx context.Context,
	routine domain.Routine,
) (*domain.Routine, error) {
	row, err := sqlc.New(r.db).SaveRoutine(ctx, sqlc.SaveRoutineParams{
		Name:            routine.Name,
		RepoID:          routine.RepoID,
		Enabled:         routine.Enabled,
		IntervalMinutes: int32(routine.IntervalMinutes), //nolint:gosec // bounded interval
		UpdatedBy:       routine.UpdatedBy,
	})
	return routineFromRowPtr(row, err)
}

// Delete removes a repo's routine and returns it; its jobs stay. An unknown one is
// not found.
func (r *RoutinesRepository) Delete(
	ctx context.Context,
	repoID uuid.UUID,
	name string,
) (*domain.Routine, error) {
	row, err := sqlc.New(r.db).DeleteRoutine(ctx, sqlc.DeleteRoutineParams{
		RepoID: repoID,
		Name:   name,
	})
	return routineFromRowPtr(row, err)
}

// Due returns the enabled scheduled routines with no job queued or running and
// none created within their interval.
func (r *RoutinesRepository) Due(ctx context.Context) ([]domain.Routine, error) {
	rows, err := sqlc.New(r.db).DueRoutines(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Routine, 0, len(rows))
	for _, row := range rows {
		out = append(out, routineFromRow(row))
	}
	return out, nil
}
