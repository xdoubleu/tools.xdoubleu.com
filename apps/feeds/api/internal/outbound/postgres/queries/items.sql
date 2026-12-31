-- name: FilterNewGUIDs :many
SELECT g.guid::text AS guid
FROM unnest($2::text[]) WITH ORDINALITY AS g (guid, ord)
WHERE NOT EXISTS (
    SELECT 1 FROM feeds.items AS i
    WHERE i.feed_id = $1 AND i.guid = g.guid
)
ORDER BY g.ord;

-- name: ExistingTitles :many
SELECT DISTINCT lower(btrim(title)) AS title
FROM feeds.items
WHERE feed_id = $1 AND lower(btrim(title)) = any($2::text[]);

-- name: InsertItem :exec
INSERT INTO feeds.items
	(feed_id, guid, title, source_url, content_html, published_at,
	 ingest_error, categories, filtered_at, filtered_rule_id)
VALUES
    (
        $1,
        $2,
        $3,
        $4,
        $5,
        coalesce(sqlc.narg('published_at')::timestamptz, now()),
        $6,
        $7,
        $8,
        $9
    )
ON CONFLICT (feed_id, guid) DO UPDATE SET
	read_at = NULL;

-- name: FillMissingCategories :exec
UPDATE feeds.items AS i
SET categories = array(
    SELECT jsonb_array_elements_text(j.labels)
    FROM jsonb_each($2::jsonb) AS j (guid, labels)
    WHERE j.guid = i.guid AND jsonb_array_length(j.labels) > 0
)
WHERE i.feed_id = $1 AND i.categories = '{}';

-- name: UpdateItem :one
UPDATE feeds.items i
SET read_at = CASE
        WHEN sqlc.narg('read')::bool IS NULL THEN i.read_at
        WHEN sqlc.narg('read')::bool THEN now()
      END,
    bookmarked = coalesce(sqlc.narg('bookmarked')::bool, i.bookmarked),
    read_progress_pct = greatest(
        i.read_progress_pct,
        coalesce(sqlc.narg('progress')::smallint, i.read_progress_pct)
    )
FROM feeds.feeds AS f
WHERE i.feed_id = f.id AND f.user_id = $1 AND i.id = $2
RETURNING
	i.id, i.feed_id, i.guid, i.title, i.source_url,
	i.content_html <> '' AS has_content, i.published_at, i.read_at, i.bookmarked,
	i.read_progress_pct, i.ingest_error, i.created_at, i.categories,
	i.filtered_at, i.filtered_rule_id, i.restored_at, i.expired_at,
	CASE WHEN f.expiry_days > 0 AND i.read_at IS NULL
		AND NOT i.bookmarked AND NOT EXISTS (
			SELECT 1 FROM feeds.item_signals AS s
			WHERE s.item_id = i.id AND s.kind = 'dismissed')
		AND i.filtered_at IS NULL
		AND i.restored_at IS NULL AND i.expired_at IS NULL
		AND i.ingest_error IS NULL
	THEN i.created_at + make_interval(days => f.expiry_days) ELSE
	'0001-01-01T00:00:00Z'::timestamptz
	END AS expires_at;

-- name: GetItemByIDForUser :one
SELECT
	i.id,
i.feed_id,
i.guid,
i.title,
i.source_url,
	i.content_html,
i.published_at,
i.read_at,
i.bookmarked,
	i.read_progress_pct,
i.ingest_error,
i.created_at,
i.categories,
	i.filtered_at,
i.filtered_rule_id,
i.restored_at,
i.expired_at,
	CASE WHEN f.expiry_days > 0 AND i.read_at IS NULL
		AND NOT i.bookmarked AND NOT EXISTS (
			SELECT 1 FROM feeds.item_signals AS s
			WHERE s.item_id = i.id AND s.kind = 'dismissed')
		AND i.filtered_at IS NULL
		AND i.restored_at IS NULL AND i.expired_at IS NULL
		AND i.ingest_error IS NULL
	THEN i.created_at + make_interval(days => f.expiry_days) ELSE
	'0001-01-01T00:00:00Z'::timestamptz
	END AS expires_at
FROM feeds.items AS i
INNER JOIN feeds.feeds AS f ON i.feed_id = f.id
WHERE f.user_id = $1 AND i.id = $2;

-- name: ListItemsByUser :many
SELECT
	i.id,
i.feed_id,
i.guid,
i.title,
i.source_url,
	i.published_at,
i.read_at,
i.bookmarked,
i.read_progress_pct,
	i.ingest_error,
i.created_at,
i.categories,
i.filtered_at,
	i.filtered_rule_id,
i.restored_at,
i.expired_at,
i.content_html <> '' AS has_content,
	CASE WHEN f.expiry_days > 0 AND i.read_at IS NULL
		AND NOT i.bookmarked AND NOT EXISTS (
			SELECT 1 FROM feeds.item_signals AS s
			WHERE s.item_id = i.id AND s.kind = 'dismissed')
		AND i.filtered_at IS NULL
		AND i.restored_at IS NULL AND i.expired_at IS NULL
		AND i.ingest_error IS NULL
	THEN i.created_at + make_interval(days => f.expiry_days) ELSE
	'0001-01-01T00:00:00Z'::timestamptz
	END AS expires_at
FROM feeds.items AS i
INNER JOIN feeds.feeds AS f ON i.feed_id = f.id
WHERE f.user_id = $1 AND i.ingest_error IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM feeds.item_signals AS s
      WHERE s.item_id = i.id AND s.kind = 'dismissed')
  AND i.filtered_at IS NULL AND i.expired_at IS NULL
  AND ($4::bool = FALSE OR i.read_at IS NULL)
  AND (sqlc.narg('feed_id')::uuid IS NULL OR i.feed_id = sqlc.narg('feed_id'))
  AND ($5::bool = FALSE OR i.bookmarked = TRUE)
ORDER BY i.published_at DESC, i.created_at DESC
LIMIT $2 OFFSET $3;

-- name: CountUnread :one
SELECT count(*)
FROM feeds.items AS i
INNER JOIN feeds.feeds AS f ON i.feed_id = f.id
WHERE f.user_id = $1 AND i.ingest_error IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM feeds.item_signals AS s
      WHERE s.item_id = i.id AND s.kind = 'dismissed')
  AND i.read_at IS NULL AND i.filtered_at IS NULL
  AND i.expired_at IS NULL;

-- name: RecentPublishedAt :many
SELECT published_at
FROM feeds.items
WHERE feed_id = $1 AND ingest_error IS NULL AND filtered_at IS NULL
ORDER BY published_at DESC
LIMIT $2;

-- name: FeedStats :many
WITH gaps AS (
	SELECT
		feed_id,
		extract(EPOCH FROM (
			published_at - lag(published_at) OVER (
				PARTITION BY feed_id ORDER BY published_at
			)
		)) / 3600.0 AS gap_hours
	FROM feeds.items
	WHERE ingest_error IS NULL AND filtered_at IS NULL
	  AND expired_at IS NULL
),

avg_gaps AS (
	SELECT
feed_id,
avg(gap_hours) AS avg_interval_hours
	FROM gaps
	WHERE gap_hours IS NOT NULL
	GROUP BY feed_id
)

SELECT
	f.id,
	f.title,
	count(i.id) AS item_count,
	coalesce(ag.avg_interval_hours, 0)::float8 AS avg_interval_hours,
	coalesce(avg(CASE WHEN i.read_at IS NOT NULL THEN 1 ELSE 0 END), 0)::float8
		AS read_rate,
	coalesce(avg(i.read_progress_pct), 0)::float8 AS avg_read_progress_pct
FROM feeds.feeds AS f
LEFT JOIN feeds.items AS i ON f.id = i.feed_id AND i.ingest_error IS NULL
    AND i.filtered_at IS NULL AND i.expired_at IS NULL
LEFT JOIN avg_gaps AS ag ON f.id = ag.feed_id
WHERE f.user_id = $1
GROUP BY f.id, f.title, ag.avg_interval_hours
ORDER BY f.title, f.url;

-- name: ItemsPerDay :many
SELECT
date_trunc('day', i.created_at)::timestamptz AS day,
count(*) AS count
FROM feeds.items AS i
INNER JOIN feeds.feeds AS f ON i.feed_id = f.id
WHERE f.user_id = $1 AND i.ingest_error IS NULL AND i.filtered_at IS NULL
  AND i.created_at >= $2
GROUP BY day
ORDER BY day;

-- name: ListEngaged :many
SELECT
i.id,
i.title,
f.title AS feed_title,
i.categories,
i.read_at,
       i.bookmarked,
       i.read_progress_pct,
exists(
           SELECT 1 FROM feeds.item_signals AS s
           WHERE s.item_id = i.id AND s.kind = 'dismissed') AS dismissed
FROM feeds.items AS i
INNER JOIN feeds.feeds AS f ON i.feed_id = f.id
WHERE f.user_id = $1 AND i.ingest_error IS NULL
  AND i.filtered_at IS NULL
  AND (i.read_at IS NOT NULL OR i.bookmarked OR EXISTS (
      SELECT 1 FROM feeds.item_signals AS s
      WHERE s.item_id = i.id AND s.kind = 'dismissed'))
ORDER BY i.published_at;

-- name: ExpireDue :execrows
UPDATE feeds.items i
SET expired_at = now()
FROM feeds.feeds AS f
WHERE i.feed_id = f.id AND f.expiry_days > 0
  AND i.read_at IS NULL
  AND NOT i.bookmarked AND NOT EXISTS (
      SELECT 1 FROM feeds.item_signals AS s
      WHERE s.item_id = i.id AND s.kind = 'dismissed')
  AND i.filtered_at IS NULL
  AND i.restored_at IS NULL AND i.expired_at IS NULL
  AND i.ingest_error IS NULL
  AND i.created_at + make_interval(days => f.expiry_days) <= now();

-- name: ListExpiredByUser :many
SELECT
	i.id,
i.feed_id,
i.guid,
i.title,
i.source_url,
	i.published_at,
i.read_at,
i.bookmarked,
i.read_progress_pct,
	i.ingest_error,
i.created_at,
i.categories,
i.filtered_at,
	i.filtered_rule_id,
i.restored_at,
i.expired_at,
i.content_html <> '' AS has_content,
	CASE WHEN f.expiry_days > 0 AND i.read_at IS NULL
		AND NOT i.bookmarked AND NOT EXISTS (
			SELECT 1 FROM feeds.item_signals AS s
			WHERE s.item_id = i.id AND s.kind = 'dismissed')
		AND i.filtered_at IS NULL
		AND i.restored_at IS NULL AND i.expired_at IS NULL
		AND i.ingest_error IS NULL
	THEN i.created_at + make_interval(days => f.expiry_days) ELSE
	'0001-01-01T00:00:00Z'::timestamptz
	END AS expires_at
FROM feeds.items AS i
INNER JOIN feeds.feeds AS f ON i.feed_id = f.id
WHERE f.user_id = $1 AND i.expired_at IS NOT NULL
  AND (sqlc.narg('feed_id')::uuid IS NULL OR i.feed_id = sqlc.narg('feed_id'))
ORDER BY i.expired_at DESC, i.id ASC
LIMIT $2 OFFSET $3;

-- name: RestoreExpired :one
UPDATE feeds.items i
SET expired_at = NULL, restored_at = now()
FROM feeds.feeds AS f
WHERE i.feed_id = f.id AND f.user_id = $1 AND i.id = $2
  AND i.expired_at IS NOT NULL
RETURNING
	i.id, i.feed_id, i.guid, i.title, i.source_url,
	i.content_html <> '' AS has_content, i.published_at, i.read_at, i.bookmarked,
	i.read_progress_pct, i.ingest_error, i.created_at, i.categories,
	i.filtered_at, i.filtered_rule_id, i.restored_at, i.expired_at,
	CASE WHEN f.expiry_days > 0 AND i.read_at IS NULL
		AND NOT i.bookmarked AND NOT EXISTS (
			SELECT 1 FROM feeds.item_signals AS s
			WHERE s.item_id = i.id AND s.kind = 'dismissed')
		AND i.filtered_at IS NULL
		AND i.restored_at IS NULL AND i.expired_at IS NULL
		AND i.ingest_error IS NULL
	THEN i.created_at + make_interval(days => f.expiry_days) ELSE
	'0001-01-01T00:00:00Z'::timestamptz
	END AS expires_at;

-- name: DigestNewest :many
SELECT
i.title,
f.title AS feed_title,
i.source_url AS url,
	CASE WHEN f.expiry_days > 0 AND i.read_at IS NULL
		AND NOT i.bookmarked AND NOT EXISTS (
			SELECT 1 FROM feeds.item_signals AS s
			WHERE s.item_id = i.id AND s.kind = 'dismissed')
		AND i.filtered_at IS NULL
		AND i.restored_at IS NULL AND i.expired_at IS NULL
		AND i.ingest_error IS NULL
	THEN i.created_at + make_interval(days => f.expiry_days) ELSE
	'0001-01-01T00:00:00Z'::timestamptz
	END AS expires_at
FROM feeds.items AS i
INNER JOIN feeds.feeds AS f ON i.feed_id = f.id
WHERE i.ingest_error IS NULL AND NOT EXISTS (
      SELECT 1 FROM feeds.item_signals AS s
      WHERE s.item_id = i.id AND s.kind = 'dismissed')
  AND i.read_at IS NULL AND i.filtered_at IS NULL
  AND i.expired_at IS NULL
ORDER BY i.published_at DESC, i.created_at DESC
LIMIT $1;

-- name: DigestLastChance :many
SELECT
i.title,
f.title AS feed_title,
i.source_url AS url,
	CASE WHEN f.expiry_days > 0 AND i.read_at IS NULL
		AND NOT i.bookmarked AND NOT EXISTS (
			SELECT 1 FROM feeds.item_signals AS s
			WHERE s.item_id = i.id AND s.kind = 'dismissed')
		AND i.filtered_at IS NULL
		AND i.restored_at IS NULL AND i.expired_at IS NULL
		AND i.ingest_error IS NULL
	THEN i.created_at + make_interval(days => f.expiry_days) ELSE
	'0001-01-01T00:00:00Z'::timestamptz
	END AS expires_at
FROM feeds.items AS i
INNER JOIN feeds.feeds AS f ON i.feed_id = f.id
WHERE f.expiry_days > 0 AND i.read_at IS NULL
  AND NOT i.bookmarked AND NOT EXISTS (
      SELECT 1 FROM feeds.item_signals AS s
      WHERE s.item_id = i.id AND s.kind = 'dismissed')
  AND i.filtered_at IS NULL
  AND i.restored_at IS NULL AND i.expired_at IS NULL
  AND i.ingest_error IS NULL
  AND i.created_at + make_interval(days => f.expiry_days)
      <= now() + make_interval(secs => $2)
ORDER BY i.created_at + make_interval(days => f.expiry_days), i.id
LIMIT $1;

-- name: ListFilteredByUser :many
SELECT
	i.id,
i.feed_id,
i.guid,
i.title,
i.source_url,
	i.published_at,
i.read_at,
i.bookmarked,
i.read_progress_pct,
	i.ingest_error,
i.created_at,
i.categories,
i.filtered_at,
	i.filtered_rule_id,
i.restored_at,
i.expired_at,
r.id AS rule_id,
	r.feed_id AS rule_feed_id,
	r.kind AS rule_kind,
r.value AS rule_value,
r.created_at AS rule_created_at,
	i.content_html <> '' AS has_content,
CASE WHEN f.expiry_days > 0 AND i.read_at IS NULL
		AND NOT i.bookmarked AND NOT EXISTS (
			SELECT 1 FROM feeds.item_signals AS s
			WHERE s.item_id = i.id AND s.kind = 'dismissed')
		AND i.filtered_at IS NULL
		AND i.restored_at IS NULL AND i.expired_at IS NULL
		AND i.ingest_error IS NULL
	THEN i.created_at + make_interval(days => f.expiry_days) ELSE
	'0001-01-01T00:00:00Z'::timestamptz
	END AS expires_at
FROM feeds.items AS i
INNER JOIN feeds.feeds AS f ON i.feed_id = f.id
LEFT JOIN feeds.filter_rules AS r ON i.filtered_rule_id = r.id
WHERE f.user_id = $1 AND i.filtered_at IS NOT NULL
  AND (sqlc.narg('feed_id')::uuid IS NULL OR i.feed_id = sqlc.narg('feed_id'))
ORDER BY i.filtered_at DESC, i.id ASC
LIMIT $2 OFFSET $3;

-- name: Restore :one
UPDATE feeds.items i
SET filtered_at = NULL, filtered_rule_id = NULL, restored_at = now(),
    read_at = NULL,
    content_html = CASE WHEN $3::text = '' THEN i.content_html ELSE $3::text END
FROM feeds.feeds AS f
WHERE i.feed_id = f.id AND f.user_id = $1 AND i.id = $2
  AND i.filtered_at IS NOT NULL
RETURNING
	i.id, i.feed_id, i.guid, i.title, i.source_url,
	i.content_html <> '' AS has_content, i.published_at, i.read_at, i.bookmarked,
	i.read_progress_pct, i.ingest_error, i.created_at, i.categories,
	i.filtered_at, i.filtered_rule_id, i.restored_at, i.expired_at,
	CASE WHEN f.expiry_days > 0 AND i.read_at IS NULL
		AND NOT i.bookmarked AND NOT EXISTS (
			SELECT 1 FROM feeds.item_signals AS s
			WHERE s.item_id = i.id AND s.kind = 'dismissed')
		AND i.filtered_at IS NULL
		AND i.restored_at IS NULL AND i.expired_at IS NULL
		AND i.ingest_error IS NULL
	THEN i.created_at + make_interval(days => f.expiry_days) ELSE
	'0001-01-01T00:00:00Z'::timestamptz
	END AS expires_at;

-- name: RecordSignal :execrows
INSERT INTO feeds.item_signals (user_id, item_id, feed_id, topic, kind)
SELECT
f.user_id,
i.id,
i.feed_id,
lower(coalesce(i.categories[1], '')) AS topic,
$3 AS kind
FROM feeds.items AS i
INNER JOIN feeds.feeds AS f ON i.feed_id = f.id
WHERE f.user_id = $1 AND i.id = $2;

-- name: Undismiss :execrows
DELETE FROM feeds.item_signals
WHERE user_id = $1 AND item_id = $2 AND kind = 'dismissed';

-- name: SignalStats :many
SELECT
feed_id,
topic,
kind,
count(*) AS count
FROM feeds.item_signals
WHERE user_id = $1 AND at >= $2
GROUP BY feed_id, topic, kind;

-- name: ListCuratedCandidates :many
SELECT
	i.id,
i.feed_id,
i.guid,
i.title,
i.source_url,
	i.published_at,
i.read_at,
i.bookmarked,
i.read_progress_pct,
	i.ingest_error,
i.created_at,
i.categories,
i.filtered_at,
	i.filtered_rule_id,
i.restored_at,
i.expired_at,
f.title AS feed_title,
	i.content_html <> '' AS has_content,
	CASE WHEN f.expiry_days > 0 AND i.read_at IS NULL
		AND NOT i.bookmarked AND NOT EXISTS (
			SELECT 1 FROM feeds.item_signals AS s
			WHERE s.item_id = i.id AND s.kind = 'dismissed')
		AND i.filtered_at IS NULL
		AND i.restored_at IS NULL AND i.expired_at IS NULL
		AND i.ingest_error IS NULL
	THEN i.created_at + make_interval(days => f.expiry_days) ELSE
	'0001-01-01T00:00:00Z'::timestamptz
	END AS expires_at,
	left(btrim(regexp_replace(regexp_replace(
		left(i.content_html, 4000), '<[^>]*>', ' ', 'g'), '\s+', ' ', 'g')), 240)
		AS summary
FROM feeds.items AS i
INNER JOIN feeds.feeds AS f ON i.feed_id = f.id
WHERE f.user_id = $1 AND i.ingest_error IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM feeds.item_signals AS s
      WHERE s.item_id = i.id AND s.kind = 'dismissed')
  AND i.filtered_at IS NULL AND i.expired_at IS NULL
  AND i.read_at IS NULL
ORDER BY i.published_at DESC, i.created_at DESC
LIMIT $2;

-- name: ListSignalUsers :many
SELECT DISTINCT user_id FROM feeds.item_signals
WHERE at >= $1;

-- name: ListExpirableOlderThan :many
SELECT
	i.id,
i.feed_id,
i.guid,
i.title,
i.source_url,
	i.published_at,
i.read_at,
i.bookmarked,
i.read_progress_pct,
	i.ingest_error,
i.created_at,
i.categories,
i.filtered_at,
	i.filtered_rule_id,
i.restored_at,
i.expired_at,
i.content_html <> '' AS has_content,
	CASE WHEN f.expiry_days > 0 AND i.read_at IS NULL
		AND NOT i.bookmarked AND NOT EXISTS (
			SELECT 1 FROM feeds.item_signals AS s
			WHERE s.item_id = i.id AND s.kind = 'dismissed')
		AND i.filtered_at IS NULL
		AND i.restored_at IS NULL AND i.expired_at IS NULL
		AND i.ingest_error IS NULL
	THEN i.created_at + make_interval(days => f.expiry_days) ELSE
	'0001-01-01T00:00:00Z'::timestamptz
	END AS expires_at
FROM feeds.items AS i
INNER JOIN feeds.feeds AS f ON i.feed_id = f.id
WHERE f.user_id = $1 AND i.read_at IS NULL
  AND NOT i.bookmarked AND NOT EXISTS (
      SELECT 1 FROM feeds.item_signals AS s
      WHERE s.item_id = i.id AND s.kind = 'dismissed')
  AND i.filtered_at IS NULL
  AND i.restored_at IS NULL AND i.expired_at IS NULL
  AND i.ingest_error IS NULL
  AND i.created_at < $2
ORDER BY i.created_at
LIMIT $3;

-- name: ExpireIDs :execrows
UPDATE feeds.items i
SET expired_at = now()
FROM feeds.feeds AS f
WHERE i.feed_id = f.id AND i.read_at IS NULL
  AND NOT i.bookmarked AND NOT EXISTS (
      SELECT 1 FROM feeds.item_signals AS s
      WHERE s.item_id = i.id AND s.kind = 'dismissed')
  AND i.filtered_at IS NULL
  AND i.restored_at IS NULL AND i.expired_at IS NULL
  AND i.ingest_error IS NULL
  AND i.id = any($1::uuid[]);

-- name: SearchItemsByUser :many
SELECT
	i.id,
	i.title
FROM feeds.items AS i
INNER JOIN feeds.feeds AS f ON i.feed_id = f.id
WHERE f.user_id = $1
  AND i.ingest_error IS NULL
  AND i.title ILIKE '%' || sqlc.arg('query')::text || '%'
ORDER BY i.published_at DESC, i.created_at DESC
LIMIT $2;

-- name: InsertItems :exec
INSERT INTO feeds.items
	(feed_id, guid, title, source_url, content_html, published_at,
	 ingest_error, categories, filtered_at, filtered_rule_id)
SELECT
	(e ->> 'feed_id')::uuid AS feed_id,
	e ->> 'guid' AS guid,
	e ->> 'title' AS title,
	e ->> 'source_url' AS source_url,
	e ->> 'html' AS content_html,
	coalesce(
		(e ->> 'published_at')::timestamptz, now()
	) AS published_at,
	e ->> 'ingest_error' AS ingest_error,
	array(
		SELECT jsonb_array_elements_text(e -> 'categories')
	) AS categories,
	(e ->> 'filtered_at')::timestamptz AS filtered_at,
	(e ->> 'filtered_rule_id')::uuid AS filtered_rule_id
FROM jsonb_array_elements(sqlc.arg('items')::jsonb) AS t (e)
ON CONFLICT (feed_id, guid) DO UPDATE SET
	read_at = NULL;
