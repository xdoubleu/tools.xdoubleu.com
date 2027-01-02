package repositories

import (
	"context"
	"time"

	"tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// jobRunsRetention bounds global.job_runs; pruned on insert.
const jobRunsRetention = 90 * 24 * time.Hour

type JobRunsRepository struct {
	db postgres.DB
}

func NewJobRunsRepository(db postgres.DB) *JobRunsRepository {
	return &JobRunsRepository{db: db}
}

func (r *JobRunsRepository) Insert(ctx context.Context, run domain.JobRun) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO global.job_runs (job_id, started_at, duration_ms, success, error)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''))
	`, run.JobID, run.StartedAt, run.DurationMs, run.Success, run.Error)
	if err != nil {
		return err
	}

	_, err = r.db.Exec(ctx,
		`DELETE FROM global.job_runs WHERE started_at < $1`,
		time.Now().Add(-jobRunsRetention),
	)
	return err
}

// LastSuccessAt returns the start of jobID's last successful run, or nil.
func (r *JobRunsRepository) LastSuccessAt(
	ctx context.Context,
	jobID string,
) (*time.Time, error) {
	var t *time.Time
	err := r.db.QueryRow(ctx, `
		SELECT MAX(started_at) FROM global.job_runs WHERE job_id = $1 AND success
	`, jobID).Scan(&t)
	return t, err
}

// Stats aggregates runs per job since the given time.
func (r *JobRunsRepository) Stats(
	ctx context.Context,
	since time.Time,
) ([]domain.JobStats, error) {
	rows, err := r.db.Query(ctx, `
		SELECT job_id,
		       COUNT(*),
		       COUNT(*) FILTER (WHERE NOT success),
		       COALESCE(AVG(duration_ms), 0)::bigint,
		       MAX(started_at)
		FROM global.job_runs
		WHERE started_at >= $1
		GROUP BY job_id
		ORDER BY job_id
	`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var stats []domain.JobStats
	for rows.Next() {
		var s domain.JobStats
		if err = rows.Scan(
			&s.JobID,
			&s.TotalRuns,
			&s.FailedRuns,
			&s.AvgDurationMs,
			&s.LastRunAt,
		); err != nil {
			return nil, err
		}
		stats = append(stats, s)
	}

	return stats, rows.Err()
}

// ListRecent returns the most recent runs across all jobs, newest first.
func (r *JobRunsRepository) ListRecent(
	ctx context.Context,
	since time.Time,
	limit int,
) ([]domain.JobRun, error) {
	rows, err := r.db.Query(ctx, `
		SELECT job_id, started_at, duration_ms, success, COALESCE(error, '')
		FROM global.job_runs
		WHERE started_at >= $1
		ORDER BY started_at DESC
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var runs []domain.JobRun
	for rows.Next() {
		var run domain.JobRun
		if err = rows.Scan(
			&run.JobID,
			&run.StartedAt,
			&run.DurationMs,
			&run.Success,
			&run.Error,
		); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}

	return runs, rows.Err()
}
