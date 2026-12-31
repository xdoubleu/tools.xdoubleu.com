-- name: ListDropSuggestions :many
WITH counts AS (
    SELECT
i.feed_id,
count(*) AS item_count,
        count(*) FILTER (WHERE EXISTS (
            SELECT 1 FROM feeds.item_signals AS s
            WHERE s.item_id = i.id AND s.kind = 'dismissed')) AS dismissed_count
    FROM feeds.items AS i
    INNER JOIN feeds.feeds AS f ON i.feed_id = f.id
    WHERE f.user_id = sqlc.arg('user_id')::text
      AND i.published_at >= sqlc.arg('since')::timestamptz
      AND i.ingest_error IS NULL AND i.filtered_at IS NULL
    GROUP BY i.feed_id
),

candidates AS (
    SELECT
f.id,
f.title,
f.consecutive_failures,
        coalesce(f.url, '') AS url,
coalesce(f.last_error, '') AS last_error,
        coalesce(c.item_count, 0) AS item_count,
        coalesce(c.dismissed_count, 0) AS dismissed_count,
        f.consecutive_failures >= sqlc.arg('min_failures')::int AS failing
    FROM feeds.feeds AS f
    LEFT JOIN counts AS c ON f.id = c.feed_id
    WHERE f.user_id = sqlc.arg('user_id')::text
)

SELECT
id,
title,
url,
    consecutive_failures,
    last_error,
item_count,
dismissed_count,
CASE WHEN failing THEN sqlc.arg('failing_reason')::text
        ELSE sqlc.arg('dismissed_reason')::text END AS reason
FROM candidates
WHERE (failing OR (item_count >= sqlc.arg('min_items')::bigint
        AND dismissed_count * 100
        >= item_count * sqlc.arg('min_dismissed_pct')::bigint
        )
        )
  AND NOT EXISTS (
      SELECT 1 FROM feeds.dismissed_drop_suggestions AS d
      WHERE d.user_id = sqlc.arg('user_id')::text AND d.feed_id = candidates.id
  )
ORDER BY failing DESC,
    dismissed_count::float8 / nullif(item_count, 0) DESC NULLS LAST,
    title, id ASC;

-- name: DismissDropSuggestion :one
WITH f AS (
    SELECT id FROM feeds.feeds
    WHERE id = sqlc.arg('feed_id')::uuid
      AND user_id = sqlc.arg('user_id')::text
),

ins AS (
    INSERT INTO feeds.dismissed_drop_suggestions (user_id, feed_id)
    SELECT
sqlc.arg('user_id')::text AS user_id,
f.id
FROM f
    ON CONFLICT DO NOTHING
)

SELECT exists(SELECT 1 FROM f);
