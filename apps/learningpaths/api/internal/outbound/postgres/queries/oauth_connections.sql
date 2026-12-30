-- name: GetOAuthConnection :one
SELECT access_token, refresh_token, expires_at, connected_at, updated_at,
	requested_scope
FROM learningpaths.oauth_connections
WHERE user_id = $1 AND provider = $2;

-- name: UpsertOAuthConnection :exec
INSERT INTO learningpaths.oauth_connections
	(user_id, provider, access_token, refresh_token, expires_at,
	 requested_scope)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (user_id, provider) DO UPDATE SET
	access_token    = EXCLUDED.access_token,
	refresh_token   = EXCLUDED.refresh_token,
	expires_at      = EXCLUDED.expires_at,
	requested_scope = EXCLUDED.requested_scope,
	connected_at    = now(),
	updated_at      = now();

-- name: UpdateOAuthToken :exec
UPDATE learningpaths.oauth_connections
SET access_token = $3, refresh_token = $4, expires_at = $5,
    updated_at = now()
WHERE user_id = $1 AND provider = $2;

-- name: DeleteOAuthConnection :exec
DELETE FROM learningpaths.oauth_connections
WHERE user_id = $1 AND provider = $2;

-- name: GetOAuthConnectionStatus :one
SELECT connected_at, updated_at, requested_scope
FROM learningpaths.oauth_connections
WHERE user_id = $1 AND provider = $2;

-- name: ListTodoistUserIDs :many
SELECT user_id FROM learningpaths.oauth_connections
WHERE provider = $1
ORDER BY user_id;
