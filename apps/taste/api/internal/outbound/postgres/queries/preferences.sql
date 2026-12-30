-- name: GetEmailNewPicks :one
SELECT email_new_picks FROM taste.preferences
WHERE user_id = $1;

-- name: SetEmailNewPicks :exec
INSERT INTO taste.preferences (user_id, email_new_picks) VALUES ($1, $2)
ON CONFLICT (user_id) DO UPDATE SET email_new_picks = excluded.email_new_picks;
