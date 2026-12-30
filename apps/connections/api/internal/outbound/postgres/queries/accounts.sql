-- name: GetAccount :one
SELECT
	access_token,
	refresh_token,
	expires_at,
	scopes
FROM connections.accounts
WHERE site = $1 AND person_id IS NOT DISTINCT FROM $2;

-- name: LockAccount :one
SELECT
	access_token,
	refresh_token,
	expires_at
FROM connections.accounts
WHERE site = $1 AND person_id IS NOT DISTINCT FROM $2
FOR UPDATE;

-- name: SaveAccount :exec
INSERT INTO connections.accounts (
	site, person_id, access_token, refresh_token, expires_at, scopes,
	connected_by
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (site, person_id) DO UPDATE SET
	access_token = excluded.access_token,
	refresh_token = excluded.refresh_token,
	expires_at = excluded.expires_at,
	scopes = excluded.scopes,
	connected_by = excluded.connected_by,
	connected_at = now();

-- name: DeleteAccount :execrows
DELETE FROM connections.accounts
WHERE site = $1 AND person_id IS NOT DISTINCT FROM $2;

-- name: UpdateAccountToken :exec
UPDATE connections.accounts
SET access_token = $3, refresh_token = $4, expires_at = $5
WHERE site = $1 AND person_id IS NOT DISTINCT FROM $2;

-- name: RemoveAccount :one
DELETE FROM connections.accounts
WHERE site = $1 AND person_id IS NOT DISTINCT FROM $2
RETURNING access_token, refresh_token, expires_at;

-- name: ListAccounts :many
SELECT
	site,
	scopes,
	connected_at
FROM connections.accounts
WHERE person_id IS NOT DISTINCT FROM $1;

-- name: PersonalAccounts :many
SELECT
	site,
	person_id
FROM connections.accounts
WHERE person_id IS NOT NULL
ORDER BY person_id, site;
