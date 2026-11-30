package repositories

import (
	"context"
	"time"

	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/platform/factory/internal/models"
)

const maxRedListed = 50

// Stats summarises the jobs created since the given time: where their time
// went per phase, a per-day trend with the first-CI verdicts, and the pull
// requests whose first settled CI run was red. Pickup is the wait from queued
// to started.
func (r *JobsRepository) Stats(
	ctx context.Context,
	since time.Time,
) (*models.FactoryJobStats, error) {
	var out models.FactoryJobStats
	phases, err := r.db.Query(ctx, `
		SELECT phase, count(v),
			COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY v), 0),
			COALESCE(percentile_cont(0.9) WITHIN GROUP (ORDER BY v), 0)
		FROM (
			SELECT unnest(ARRAY['pickup', 'agent', 'gates', 'publish', 'ci',
					'merge', 'total']) AS phase,
				unnest(ARRAY[extract(epoch FROM started_at - created_at),
					agent_seconds, gates_seconds, publish_seconds, ci_seconds,
					merge_seconds, total_seconds]) AS v
			FROM factory.jobs WHERE created_at >= $1 AND kind = 'task'
		) t WHERE v IS NOT NULL
		GROUP BY phase`, since)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer phases.Close()
	for phases.Next() {
		var p models.PhaseStat
		if err = phases.Scan(&p.Phase, &p.Jobs, &p.Median, &p.P90); err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		out.Phases = append(out.Phases, p)
	}
	if err = phases.Err(); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	days, err := r.db.Query(ctx, `
		SELECT date_trunc('day', created_at AT TIME ZONE 'UTC') AS day, count(*),
			COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY total_seconds), 0),
			count(*) FILTER (WHERE first_pr_ci = 'passing'),
			count(*) FILTER (WHERE first_pr_ci = 'failing')
		FROM factory.jobs WHERE created_at >= $1 AND kind = 'task'
		GROUP BY day ORDER BY day`, since)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer days.Close()
	for days.Next() {
		var d models.JobDay
		if err = days.Scan(&d.Day, &d.Jobs, &d.MedianTotal, &d.FirstGreen,
			&d.FirstRed); err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		out.Days = append(out.Days, d)
	}
	if err = days.Err(); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	red, err := r.db.Query(ctx, `
		SELECT id,
			COALESCE((SELECT number FROM factory.tasks WHERE id = task_id), 0),
			pr_url, created_at
		FROM factory.jobs
		WHERE created_at >= $1 AND kind = 'task' AND first_pr_ci = 'failing'
		ORDER BY created_at DESC LIMIT $2`, since, maxRedListed)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer red.Close()
	for red.Next() {
		var f models.RedFirstRun
		if err = red.Scan(&f.JobID, &f.TaskNumber, &f.PRURL, &f.CreatedAt); err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		out.Red = append(out.Red, f)
	}
	return &out, postgres.PgxErrorToHTTPError(red.Err())
}
