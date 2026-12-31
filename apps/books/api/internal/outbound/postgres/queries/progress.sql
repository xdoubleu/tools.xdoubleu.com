-- name: ListProgressByDates :many
SELECT
value,
date
FROM books.progress
WHERE user_id = sqlc.arg('user_id')
  AND date >= sqlc.arg('date_start')
  AND date <= sqlc.arg('date_end')
ORDER BY date ASC;

-- name: GetLastProgressBefore :one
SELECT value
FROM books.progress
WHERE user_id = sqlc.arg('user_id')
  AND date < sqlc.arg('date')::date
ORDER BY date DESC
LIMIT 1;

-- name: UpsertProgress :exec
INSERT INTO books.progress (user_id, date, value)
VALUES (sqlc.arg('user_id'), sqlc.arg('date'), sqlc.arg('value'))
ON CONFLICT (user_id, date)
DO UPDATE SET value = excluded.value;
