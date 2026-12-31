-- name: ListFilterRuleSuggestions :many
WITH counts AS (
    SELECT
i.feed_id,
lower(c.label) AS key,
min(c.label)::text AS category,
        count(*) AS item_count,
        count(*) FILTER (WHERE i.read_at IS NOT NULL) AS read_count
    FROM feeds.items AS i
    INNER JOIN feeds.feeds AS f ON i.feed_id = f.id
    CROSS JOIN LATERAL unnest(i.categories) AS c (label)
    WHERE f.user_id = sqlc.arg('user_id')::text
      AND i.published_at >= sqlc.arg('since')::timestamptz
      AND i.ingest_error IS NULL AND i.filtered_at IS NULL
      AND i.restored_at IS NULL AND i.expired_at IS NULL
    GROUP BY i.feed_id, lower(c.label)
)

SELECT
s.feed_id,
f.title,
s.category,
s.item_count,
    s.read_count,
coalesce(f.url, '') AS url
FROM counts AS s
INNER JOIN feeds.feeds AS f ON s.feed_id = f.id
WHERE s.item_count >= sqlc.arg('min_items')::bigint
  AND s.read_count * 100 <= s.item_count * sqlc.arg('max_read_pct')::bigint
  AND octet_length(s.category) <= sqlc.arg('max_category_len')::int
  AND NOT EXISTS (
      SELECT 1 FROM feeds.filter_rules AS r
      WHERE r.user_id = sqlc.arg('user_id')::text AND r.kind = 'category'
        AND (r.feed_id IS NULL OR r.feed_id = s.feed_id)
        AND lower(r.value) = s.key
  )
  AND NOT EXISTS (
      SELECT 1 FROM feeds.dismissed_rule_suggestions AS d
      WHERE d.user_id = sqlc.arg('user_id')::text AND d.feed_id = s.feed_id
        AND lower(d.category) = s.key
  )
ORDER BY s.read_count::float8 / s.item_count, s.item_count DESC,
    f.title ASC, s.key ASC;

-- name: DismissFilterRuleSuggestion :one
WITH f AS (
    SELECT id FROM feeds.feeds
    WHERE id = sqlc.arg('feed_id')::uuid
      AND user_id = sqlc.arg('user_id')::text
),

ins AS (
    INSERT INTO feeds.dismissed_rule_suggestions
        (user_id, feed_id, category)
    SELECT
sqlc.arg('user_id')::text AS user_id,
f.id,
sqlc.arg('category')::text AS category
FROM f
    ON CONFLICT (user_id, feed_id, lower(category)) DO NOTHING
)

SELECT exists(SELECT 1 FROM f);
