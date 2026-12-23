package repositories

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
)

type RoutinesRepository struct {
	db postgres.DB
}

const routineColumns = `name, repo_id, enabled, interval_minutes, created_at,
	updated_by`

func scanRoutine(row rowScanner) (*domain.Routine, error) {
	var r domain.Routine
	err := row.Scan(&r.Name, &r.RepoID, &r.Enabled, &r.IntervalMinutes, &r.CreatedAt,
		&r.UpdatedBy)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &r, nil
}

func (r *RoutinesRepository) rows(
	ctx context.Context,
	query string,
) ([]domain.Routine, error) {
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.Routine{}
	for rows.Next() {
		routine, scanErr := scanRoutine(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, *routine)
	}
	return out, rows.Err()
}

// List returns every routine by repo and name.
func (r *RoutinesRepository) List(ctx context.Context) ([]domain.Routine, error) {
	return r.rows(ctx,
		`SELECT `+routineColumns+` FROM factory.routines ORDER BY repo_id, name`)
}

// Get returns one routine of a repo; an unknown one is not found.
func (r *RoutinesRepository) Get(
	ctx context.Context,
	repoID uuid.UUID,
	name string,
) (*domain.Routine, error) {
	return scanRoutine(r.db.QueryRow(ctx,
		`SELECT `+routineColumns+` FROM factory.routines
		WHERE repo_id = $1 AND name = $2`, repoID, name))
}

// Save creates a routine of a repo or changes its flag and interval.
func (r *RoutinesRepository) Save(
	ctx context.Context,
	routine domain.Routine,
) (*domain.Routine, error) {
	return scanRoutine(r.db.QueryRow(ctx, `
		INSERT INTO factory.routines (name, repo_id, enabled, interval_minutes, updated_by)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (repo_id, name) DO UPDATE SET
			enabled = EXCLUDED.enabled,
			interval_minutes = EXCLUDED.interval_minutes,
			updated_by = EXCLUDED.updated_by
		RETURNING `+routineColumns,
		routine.Name, routine.RepoID, routine.Enabled, routine.IntervalMinutes,
		routine.UpdatedBy))
}

// Delete removes a repo's routine and returns it; its jobs stay. An unknown one is
// not found.
func (r *RoutinesRepository) Delete(
	ctx context.Context,
	repoID uuid.UUID,
	name string,
) (*domain.Routine, error) {
	return scanRoutine(r.db.QueryRow(ctx,
		`DELETE FROM factory.routines WHERE repo_id = $1 AND name = $2
		RETURNING `+routineColumns, repoID, name))
}

// Due returns the enabled scheduled routines with no job queued or running and
// none created within their interval.
func (r *RoutinesRepository) Due(ctx context.Context) ([]domain.Routine, error) {
	return r.rows(ctx, `
		SELECT `+routineColumns+` FROM factory.routines r
		WHERE enabled AND interval_minutes > 0 AND NOT EXISTS (
			SELECT 1 FROM factory.jobs j WHERE j.routine = r.name AND j.repo_id = r.repo_id AND (
				j.status IN ('queued', 'running')
				OR j.created_at > now() - make_interval(mins => r.interval_minutes)
			)
		)
		ORDER BY repo_id, name`)
}
