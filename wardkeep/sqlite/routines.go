package sqlite

import (
	"context"
	"database/sql"

	"tools.xdoubleu.com/wardkeep/models"
)

type routines struct {
	db *sql.DB
}

const routineColumns = `name, repo_id, enabled, interval_minutes, created_at,
	updated_by`

func scanRoutine(row rowScanner) (*models.Routine, error) {
	var r models.Routine
	var created int64
	err := row.Scan(&r.Name, &r.RepoID, &r.Enabled, &r.IntervalMinutes, &created,
		&r.UpdatedBy)
	if err != nil {
		return nil, storageErr(err)
	}
	r.CreatedAt = fromMicros(created)
	return &r, nil
}

func (r *routines) rows(
	ctx context.Context,
	query string,
	args ...any,
) ([]models.Routine, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.Routine{}
	for rows.Next() {
		routine, scanErr := scanRoutine(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, *routine)
	}
	return out, rows.Err()
}

// List returns every routine by name.
func (r *routines) List(ctx context.Context) ([]models.Routine, error) {
	return r.rows(ctx, `SELECT `+routineColumns+` FROM routines ORDER BY name`)
}

// Get returns one routine; an unknown name is not found.
func (r *routines) Get(ctx context.Context, name string) (*models.Routine, error) {
	return scanRoutine(r.db.QueryRowContext(ctx,
		`SELECT `+routineColumns+` FROM routines WHERE name = ?`, name))
}

// Save creates a routine or changes its repo, flag and interval.
func (r *routines) Save(
	ctx context.Context,
	routine models.Routine,
) (*models.Routine, error) {
	return scanRoutine(r.db.QueryRowContext(ctx, `
		INSERT INTO routines
			(name, repo_id, enabled, interval_minutes, updated_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (name) DO UPDATE SET
			repo_id = excluded.repo_id, enabled = excluded.enabled,
			interval_minutes = excluded.interval_minutes,
			updated_by = excluded.updated_by
		RETURNING `+routineColumns,
		routine.Name, routine.RepoID, routine.Enabled, routine.IntervalMinutes,
		routine.UpdatedBy, micros(now())))
}

// Delete removes a routine and returns it; its jobs stay.
func (r *routines) Delete(ctx context.Context, name string) (*models.Routine, error) {
	return scanRoutine(r.db.QueryRowContext(ctx,
		`DELETE FROM routines WHERE name = ? RETURNING `+routineColumns, name))
}

// Due returns the enabled scheduled routines with no job queued or running and
// none created within their interval.
func (r *routines) Due(ctx context.Context) ([]models.Routine, error) {
	return r.rows(ctx, `
		SELECT `+routineColumns+` FROM routines r
		WHERE enabled AND interval_minutes > 0 AND NOT EXISTS (
			SELECT 1 FROM jobs j WHERE j.routine = r.name AND (
				j.status IN ('queued', 'running')
				OR j.created_at > ? - r.interval_minutes * 60000000
			)
		)
		ORDER BY name`, micros(now()))
}
