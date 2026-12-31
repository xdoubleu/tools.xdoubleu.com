-- name: UpsertBookReadingState :one
INSERT INTO books.book_reading_state
    (user_id, book_id, source, percent, location, kobo_location,
     position, read_at)
VALUES (
    sqlc.arg('user_id'),
    sqlc.arg('book_id'),
    sqlc.arg('source'),
    sqlc.arg('percent'),
    sqlc.arg('location'),
    sqlc.arg('kobo_location'),
    sqlc.arg('position'),
    LEAST(sqlc.narg('read_at')::timestamptz, NOW())
)
ON CONFLICT (user_id, book_id) DO UPDATE
    SET source = excluded.source,
        percent = excluded.percent,
        location = excluded.location,
        kobo_location = excluded.kobo_location,
        position = excluded.position,
        read_at = excluded.read_at,
        updated_at = NOW()
    WHERE sqlc.narg('read_at')::timestamptz IS NULL
       OR excluded.read_at > COALESCE(
           book_reading_state.read_at, book_reading_state.updated_at)
RETURNING updated_at;

-- name: SetReadingPositionForKoboLocation :exec
UPDATE books.book_reading_state
SET position = sqlc.arg('position')
WHERE user_id = sqlc.arg('user_id') AND book_id = sqlc.arg('book_id')
  AND kobo_location = sqlc.arg('kobo_location') AND position IS NULL;

-- name: SetPhysicalReadingPosition :exec
UPDATE books.book_reading_state
SET position = sqlc.arg('position'), percent = sqlc.arg('percent')
WHERE user_id = sqlc.arg('user_id') AND book_id = sqlc.arg('book_id')
  AND updated_at = sqlc.arg('updated_at')
  AND source = sqlc.arg('physical_source')::text
  AND position IS NULL;

-- name: ClearReadingKoboLocation :exec
UPDATE books.book_reading_state
SET kobo_location = NULL, location = NULL
WHERE user_id = sqlc.arg('user_id') AND book_id = sqlc.arg('book_id')
  AND kobo_location = sqlc.arg('kobo_location');

-- name: GetBookReadingState :one
SELECT sqlc.embed(s)
FROM books.book_reading_state AS s
WHERE s.user_id = sqlc.arg('user_id') AND s.book_id = sqlc.arg('book_id');

-- name: ListBookReadingStatesByUser :many
SELECT sqlc.embed(s)
FROM books.book_reading_state AS s
WHERE s.user_id = sqlc.arg('user_id');

-- name: DeleteBookReadingState :exec
DELETE FROM books.book_reading_state
WHERE user_id = sqlc.arg('user_id') AND book_id = sqlc.arg('book_id');
