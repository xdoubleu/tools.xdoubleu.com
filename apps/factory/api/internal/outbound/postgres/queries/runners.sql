-- name: ExpireStaleRunners :exec
UPDATE factory.runners SET revoked_at = now()
WHERE revoked_at IS NULL AND token_hash IS NULL
  AND pairing_expires_at < now();

-- name: CreateRunner :one
INSERT INTO factory.runners
	(name, created_by, pairing_hash, pairing_expires_at)
VALUES ($1, $2, $3, $4)
RETURNING id, name, created_by, created_at, pairing_expires_at,
	paired_at, last_seen, version, revoked_at, jobs_off;

-- name: PairRunner :one
UPDATE factory.runners SET
	token_hash = $2, version = $3, paired_at = now(), last_seen = now(),
	pairing_hash = NULL, pairing_expires_at = NULL
WHERE pairing_hash = $1 AND pairing_expires_at > now()
  AND token_hash IS NULL AND revoked_at IS NULL
RETURNING id, name, created_by, created_at, pairing_expires_at,
	paired_at, last_seen, version, revoked_at, jobs_off;

-- name: RunnerByToken :one
SELECT
id,
name,
created_by,
created_at,
pairing_expires_at,
	paired_at,
last_seen,
version,
revoked_at,
jobs_off
FROM factory.runners
WHERE token_hash = $1 AND revoked_at IS NULL;

-- name: TouchRunner :execrows
UPDATE factory.runners
SET last_seen = now(), version = coalesce(nullif($2, ''), version)
WHERE id = $1 AND revoked_at IS NULL;

-- name: SetRunnerJobsOff :exec
UPDATE factory.runners SET jobs_off = $2
WHERE id = $1 AND jobs_off <> $2;

-- name: SetRunnerMaxJobs :exec
UPDATE factory.runners SET max_jobs = $2
WHERE id = $1;

-- name: ListRunners :many
SELECT
id,
name,
created_by,
created_at,
pairing_expires_at,
	paired_at,
last_seen,
version,
revoked_at,
jobs_off
FROM factory.runners
ORDER BY created_at DESC, id ASC;

-- name: RevokeRunner :one
UPDATE factory.runners SET revoked_at = coalesce(revoked_at, now())
WHERE id = $1
RETURNING id, name, created_by, created_at, pairing_expires_at,
	paired_at, last_seen, version, revoked_at, jobs_off;
