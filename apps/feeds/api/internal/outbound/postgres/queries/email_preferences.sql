-- name: GetDailyEmailEnabled :one
SELECT daily_email FROM feeds.email_preferences
WHERE user_id = $1;

-- name: SetDailyEmail :exec
INSERT INTO feeds.email_preferences (user_id, daily_email)
VALUES ($1, $2)
ON CONFLICT (user_id) DO UPDATE SET daily_email = excluded.daily_email;

-- name: CreateMissingEmailPreferences :exec
INSERT INTO feeds.email_preferences (user_id)
SELECT DISTINCT user_id
FROM feeds.feeds
ON CONFLICT (user_id) DO NOTHING;

-- name: ListDailyDue :many
SELECT p.user_id
FROM feeds.email_preferences AS p
WHERE p.daily_email
  AND (p.last_sent_on IS NULL OR p.last_sent_on < $1::date)
  AND EXISTS (SELECT 1 FROM feeds.feeds AS f
WHERE f.user_id = p.user_id)
ORDER BY p.user_id;

-- name: MarkDailySent :exec
UPDATE feeds.email_preferences SET last_sent_on = $2::date
WHERE user_id = $1;

-- name: GetProblemEmailEnabled :one
SELECT problem_email FROM feeds.email_preferences
WHERE user_id = $1;

-- name: SetProblemEmail :exec
INSERT INTO feeds.email_preferences (user_id, problem_email)
VALUES ($1, $2)
ON CONFLICT (user_id) DO UPDATE SET problem_email = excluded.problem_email;
