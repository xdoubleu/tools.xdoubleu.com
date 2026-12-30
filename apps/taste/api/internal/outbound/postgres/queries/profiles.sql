-- name: GetProfile :one
SELECT
sections,
model,
generated_at,
requested_at,
pending,
last_error
FROM taste.profiles
WHERE user_id = $1;

-- name: RequestProfile :execrows
INSERT INTO taste.profiles
    (user_id, requested_at, pending, recommendations_requested_at)
VALUES ($1, $2, true, $2)
ON CONFLICT (user_id) DO UPDATE
SET requested_at = excluded.requested_at, pending = true,
    recommendations_requested_at = excluded.requested_at
WHERE taste.profiles.requested_at IS null
   OR taste.profiles.requested_at < $3;

-- name: SaveGeneratedProfile :exec
INSERT INTO taste.profiles
    (user_id, sections, model, generated_at, attempted_at)
VALUES ($1, $3, $4, $2, $2)
ON CONFLICT (user_id) DO UPDATE
SET sections = excluded.sections, model = excluded.model,
    generated_at = excluded.generated_at,
    attempted_at = excluded.attempted_at, last_error = '',
    pending = COALESCE(taste.profiles.requested_at > $2, false);

-- name: SaveProfileError :exec
INSERT INTO taste.profiles (user_id, last_error, attempted_at)
VALUES ($1, $3, $2)
ON CONFLICT (user_id) DO UPDATE
SET last_error = excluded.last_error,
    attempted_at = excluded.attempted_at,
    pending = COALESCE(taste.profiles.requested_at > $2, false);

-- name: SaveEmptyProfile :exec
INSERT INTO taste.profiles (user_id, last_error, attempted_at)
VALUES ($1, $3, $2)
ON CONFLICT (user_id) DO UPDATE
SET sections = null, model = '', generated_at = null,
    last_error = excluded.last_error,
    attempted_at = excluded.attempted_at,
    pending = COALESCE(taste.profiles.requested_at > $2, false);

-- name: DueProfiles :many
SELECT u.id::text
FROM UNNEST($1::text[]) AS u (id)
LEFT JOIN taste.profiles AS p ON u.id = p.user_id
WHERE p.user_id IS null OR p.pending
   OR p.attempted_at IS null OR p.attempted_at < $2
ORDER BY u.id;
