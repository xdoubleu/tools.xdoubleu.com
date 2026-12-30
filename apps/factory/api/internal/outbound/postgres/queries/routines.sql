-- name: ListRoutines :many
SELECT
name,
repo_id,
enabled,
interval_minutes,
created_at,
updated_by
FROM factory.routines
ORDER BY repo_id, name;

-- name: GetRoutine :one
SELECT
name,
repo_id,
enabled,
interval_minutes,
created_at,
updated_by
FROM factory.routines
WHERE repo_id = $1 AND name = $2;

-- name: SaveRoutine :one
INSERT INTO
    factory.routines (name, repo_id, enabled, interval_minutes, updated_by)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (repo_id, name) DO UPDATE SET
	enabled = excluded.enabled,
	interval_minutes = excluded.interval_minutes,
	updated_by = excluded.updated_by
RETURNING name, repo_id, enabled, interval_minutes, created_at, updated_by;

-- name: DeleteRoutine :one
DELETE FROM factory.routines
WHERE repo_id = $1 AND name = $2
RETURNING name, repo_id, enabled, interval_minutes, created_at, updated_by;

-- name: DueRoutines :many
SELECT
name,
repo_id,
enabled,
interval_minutes,
created_at,
updated_by
FROM factory.routines AS r
WHERE enabled AND interval_minutes > 0 AND NOT EXISTS (
	SELECT 1
	FROM factory.jobs AS j
	WHERE j.routine = r.name AND j.repo_id = r.repo_id AND (
		j.status IN ('queued', 'running')
		OR j.created_at > now() - make_interval(mins => r.interval_minutes)
	)
)
ORDER BY repo_id, name;
