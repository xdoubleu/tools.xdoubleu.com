-- name: CreateKoboDevice :one
INSERT INTO books.kobo_devices (user_id, name, serial)
VALUES ($1, $2, NULLIF($3::text, ''))
RETURNING id, user_id, name, COALESCE(serial, '') AS serial,
	created_at, last_seen_at;

-- name: GetKoboDeviceBySerial :one
SELECT
id,
user_id,
name,
created_at,
	last_seen_at,
COALESCE(serial, '') AS serial
FROM books.kobo_devices
WHERE user_id = $1 AND serial = $2
ORDER BY created_at DESC
LIMIT 1;

-- name: ListKoboDevices :many
SELECT
id,
user_id,
name,
created_at,
	last_seen_at,
COALESCE(serial, '') AS serial
FROM books.kobo_devices
WHERE user_id = $1
ORDER BY created_at ASC;

-- name: GetKoboDevice :one
SELECT
id,
user_id,
name,
created_at,
	last_seen_at,
COALESCE(serial, '') AS serial
FROM books.kobo_devices
WHERE id = $1 AND user_id = $2;

-- name: DeleteKoboDevice :execrows
DELETE FROM books.kobo_devices
WHERE id = $1 AND user_id = $2;

-- name: AuthenticateKoboDevice :one
UPDATE books.kobo_devices
SET device_id = COALESCE(device_id, $2), last_seen_at = NOW()
WHERE user_id = $1 AND (device_id = $2 OR serial = $2)
RETURNING id;

-- name: AuthenticateKoboDeviceUnclaimed :one
UPDATE books.kobo_devices AS d
SET device_id = $2, last_seen_at = NOW()
WHERE d.id = (
	SELECT kd.id FROM books.kobo_devices AS kd
	WHERE kd.user_id = $1 AND kd.device_id IS NULL
	ORDER BY kd.created_at DESC
	LIMIT 1
)
RETURNING d.id;

-- name: GetKoboLastSeenAt :one
SELECT last_seen_at
FROM books.kobo_devices
WHERE user_id = $1
ORDER BY last_seen_at DESC NULLS LAST
LIMIT 1;

-- name: ListKoboDeviceHeld :many
SELECT
book_id,
state_updated_at
FROM books.kobo_device_reading_states
WHERE device_id = $1;

-- name: MarkKoboDeviceHeld :exec
INSERT INTO books.kobo_device_reading_states
    (device_id, book_id, state_updated_at)
SELECT
$1::uuid,
b.book_id,
c.state_updated_at
FROM UNNEST($2::uuid[]) WITH ORDINALITY AS b (book_id, ord)
INNER JOIN
    UNNEST($3::timestamptz[]) WITH ORDINALITY AS c (state_updated_at, ord)
	ON b.ord = c.ord
ON CONFLICT (device_id, book_id) DO UPDATE
    SET state_updated_at = GREATEST(
        books.kobo_device_reading_states.state_updated_at,
        excluded.state_updated_at
    );

-- name: UpsertKoboStoreBook :exec
INSERT INTO books.kobo_store_books
    (user_id, entitlement_id, isbn13, title, authors, owned)
VALUES ($1, $2, $3, $4, $5, COALESCE(sqlc.narg('owned')::boolean, FALSE))
ON CONFLICT (user_id, entitlement_id) DO UPDATE
    SET isbn13 = excluded.isbn13,
        title = excluded.title,
        authors = excluded.authors,
        owned
        = COALESCE(sqlc.narg('owned')::boolean, books.kobo_store_books.owned),
        updated_at = NOW();

-- name: GetKoboStoreBook :one
SELECT
entitlement_id,
isbn13,
title,
authors,
owned
FROM books.kobo_store_books
WHERE user_id = $1 AND entitlement_id = $2;

-- name: RecordKoboStoreOutcome :exec
UPDATE books.kobo_store_books
SET last_percent = $3, last_read_at = $4, last_outcome = $5,
    last_mirrored_at = NOW()
WHERE user_id = $1 AND entitlement_id = $2;

-- name: ListKoboStoreBooks :many
SELECT
entitlement_id,
isbn13,
title,
authors,
owned,
       last_percent,
last_read_at,
last_outcome,
last_mirrored_at,
       updated_at
FROM books.kobo_store_books
WHERE user_id = $1
ORDER BY GREATEST(last_mirrored_at, updated_at) DESC, entitlement_id;

-- name: EnqueueKEPUBConversion :exec
INSERT INTO books.kepub_conversion_requests (user_id, book_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: ListOldestKEPUBConversions :many
SELECT
user_id,
book_id
FROM books.kepub_conversion_requests
ORDER BY requested_at
LIMIT $1;

-- name: DeleteKEPUBConversion :exec
DELETE FROM books.kepub_conversion_requests
WHERE user_id = $1 AND book_id = $2;
