-- name: GetProviderIDs :one
SELECT provider_ids
FROM movies.user_settings
WHERE user_id = $1;

-- name: SetProviderIDs :exec
INSERT INTO movies.user_settings (user_id, provider_ids)
VALUES ($1, $2)
ON CONFLICT (user_id) DO UPDATE SET
    provider_ids = excluded.provider_ids,
    updated_at = now();
