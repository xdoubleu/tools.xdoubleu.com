-- name: ListRepos :many
SELECT id, owner, name, default_branch,
	time_limit_minutes, auto_pickup, require_review,
	sentry_projects, red_pr_label, red_pr_branch_prefix, alert_secret_hash,
	archived_at, created_at, updated_at
FROM factory.repos
WHERE archived_at IS NULL ORDER BY owner, name;

-- name: CreateRepo :one
INSERT INTO factory.repos
	(owner, name, default_branch,
	 time_limit_minutes, auto_pickup, require_review,
	 sentry_projects, red_pr_label, red_pr_branch_prefix)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, owner, name, default_branch,
	time_limit_minutes, auto_pickup, require_review,
	sentry_projects, red_pr_label, red_pr_branch_prefix, alert_secret_hash,
	archived_at, created_at, updated_at;

-- name: UpdateRepo :one
UPDATE factory.repos SET
	owner = $2, name = $3, default_branch = $4,
	time_limit_minutes = $5, auto_pickup = $6, require_review = $10,
	sentry_projects = $7, red_pr_label = $8, red_pr_branch_prefix = $9,
	updated_at = now()
WHERE id = $1 AND archived_at IS NULL
RETURNING id, owner, name, default_branch,
	time_limit_minutes, auto_pickup, require_review,
	sentry_projects, red_pr_label, red_pr_branch_prefix, alert_secret_hash,
	archived_at, created_at, updated_at;

-- name: GetRepo :one
SELECT id, owner, name, default_branch,
	time_limit_minutes, auto_pickup, require_review,
	sentry_projects, red_pr_label, red_pr_branch_prefix, alert_secret_hash,
	archived_at, created_at, updated_at
FROM factory.repos WHERE id = $1;

-- name: SetRepoAlertSecretHash :one
UPDATE factory.repos SET alert_secret_hash = $2, updated_at = now()
WHERE id = $1 AND archived_at IS NULL
RETURNING id, owner, name, default_branch,
	time_limit_minutes, auto_pickup, require_review,
	sentry_projects, red_pr_label, red_pr_branch_prefix, alert_secret_hash,
	archived_at, created_at, updated_at;

-- name: ArchiveRepo :one
UPDATE factory.repos SET
	archived_at = COALESCE(archived_at, now()), updated_at = now()
WHERE id = $1
RETURNING id, owner, name, default_branch,
	time_limit_minutes, auto_pickup, require_review,
	sentry_projects, red_pr_label, red_pr_branch_prefix, alert_secret_hash,
	archived_at, created_at, updated_at;

-- name: DisableRepoRoutines :exec
UPDATE factory.routines SET enabled = false WHERE repo_id = $1;

-- name: CancelRepoQueuedJobs :exec
UPDATE factory.jobs SET status = 'cancelled', finished_at = now(),
	outcome = 'The repo was removed from the board.'
WHERE repo_id = $1 AND status = 'queued';
