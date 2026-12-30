-- name: ListFeeds :many
SELECT
id,
user_id,
url,
title,
source_type,
	inbound_token,
etag,
last_modified,
last_fetched_at,
last_error,
	consecutive_failures,
notified_at,
expiry_days,
created_at,
updated_at
FROM feeds.feeds
WHERE user_id = $1
ORDER BY title, url;

-- name: ListAllFeeds :many
SELECT
id,
user_id,
url,
title,
source_type,
	inbound_token,
etag,
last_modified,
last_fetched_at,
last_error,
	consecutive_failures,
notified_at,
expiry_days,
created_at,
updated_at
FROM feeds.feeds
WHERE source_type IN ('rss', 'scrape')
ORDER BY user_id, title, url;

-- name: ListUnhealthyFeeds :many
SELECT
id,
user_id,
url,
title,
source_type,
	inbound_token,
etag,
last_modified,
last_fetched_at,
last_error,
	consecutive_failures,
notified_at,
expiry_days,
created_at,
updated_at
FROM feeds.feeds
WHERE consecutive_failures > 0
ORDER BY user_id, title, url;

-- name: GetFeedByID :one
SELECT
id,
user_id,
url,
title,
source_type,
	inbound_token,
etag,
last_modified,
last_fetched_at,
last_error,
	consecutive_failures,
notified_at,
expiry_days,
created_at,
updated_at
FROM feeds.feeds
WHERE user_id = $1 AND id = $2;

-- name: InsertFeed :one
INSERT INTO feeds.feeds
	(user_id, url, title, source_type, inbound_token)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, user_id, url, title, source_type,
	inbound_token, etag, last_modified, last_fetched_at, last_error,
	consecutive_failures, notified_at, expiry_days, created_at, updated_at;

-- name: GetFeedByInboundTokenHash :one
SELECT
id,
user_id,
url,
title,
source_type,
	inbound_token,
etag,
last_modified,
last_fetched_at,
last_error,
	consecutive_failures,
notified_at,
expiry_days,
created_at,
updated_at
FROM feeds.feeds
WHERE inbound_token = $1::text;

-- name: UpdateFeed :execrows
UPDATE feeds.feeds
SET
    title = $3,
    expiry_days = COALESCE(sqlc.narg('expiry_days')::int, expiry_days)
WHERE user_id = $1 AND id = $2;

-- name: DeleteFeed :execrows
DELETE FROM feeds.feeds
WHERE user_id = $1 AND id = $2;

-- name: SetFeedFetchResult :one
UPDATE feeds.feeds
SET etag = COALESCE($2, etag),
    last_modified = COALESCE($3, last_modified),
    last_error = sqlc.narg('fetch_error')::text,
    consecutive_failures = CASE
        WHEN sqlc.narg('fetch_error')::text IS NULL THEN 0
        ELSE consecutive_failures + 1
    END,
    last_fetched_at = NOW()
WHERE id = $1
RETURNING id, user_id, url, title, source_type,
	inbound_token, etag, last_modified, last_fetched_at, last_error,
	consecutive_failures, notified_at, expiry_days, created_at, updated_at;

-- name: MarkFeedNotified :exec
UPDATE feeds.feeds SET notified_at = NOW()
WHERE id = $1;

-- name: ClearFeedNotified :exec
UPDATE feeds.feeds SET notified_at = NULL
WHERE id = $1;
