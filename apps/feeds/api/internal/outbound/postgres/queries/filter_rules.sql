-- name: ListFilterRulesForFeed :many
SELECT
r.id,
r.user_id,
r.feed_id,
r.kind,
r.value,
r.created_at
FROM feeds.filter_rules AS r
WHERE r.user_id = $1 AND (r.feed_id IS NULL OR r.feed_id = $2)
ORDER BY r.created_at, r.id;

-- name: ListFilterRulesByUser :many
SELECT
r.id,
r.user_id,
r.feed_id,
r.kind,
r.value,
r.created_at,
    (SELECT count(*) FROM feeds.items AS i
     WHERE i.filtered_rule_id = r.id AND i.filtered_at IS NOT NULL)
    AS filtered_count
FROM feeds.filter_rules AS r
WHERE r.user_id = $1
ORDER BY r.created_at, r.id;

-- name: CreateFilterRule :one
WITH r AS (
    INSERT INTO feeds.filter_rules (user_id, feed_id, kind, value)
    SELECT
$1 AS user_id,
$2 AS feed_id,
$3 AS kind,
$4 AS value
    WHERE $2::uuid IS NULL OR EXISTS (
        SELECT 1 FROM feeds.feeds
WHERE id = $2 AND user_id = $1
    )
    RETURNING id, user_id, feed_id, kind, value, created_at
),

filtered AS (
    UPDATE feeds.items i
    SET filtered_at = now(), filtered_rule_id = r.id
    FROM r, feeds.feeds AS f
    WHERE f.id = i.feed_id AND f.user_id = r.user_id
      AND (r.feed_id IS NULL OR i.feed_id = r.feed_id)
      AND i.ingest_error IS NULL AND i.read_at IS NULL
      AND NOT i.bookmarked AND NOT EXISTS (
          SELECT 1 FROM feeds.item_signals AS s
          WHERE s.item_id = i.id AND s.kind = 'dismissed')
      AND i.filtered_at IS NULL AND i.restored_at IS NULL
      AND i.expired_at IS NULL
      AND CASE r.kind
        WHEN 'category' THEN EXISTS (
            SELECT 1 FROM unnest(i.categories) AS c (label)
            INNER JOIN r ON lower(c.label) = lower(r.value)
        )
        ELSE strpos(lower(i.title), lower(r.value)) > 0
      END
    RETURNING i.id
)

SELECT
r.id,
r.user_id,
r.feed_id,
r.kind,
r.value,
r.created_at,
    (SELECT count(*) FROM filtered) AS filtered_count
FROM r;

-- name: DeleteFilterRule :execrows
DELETE FROM feeds.filter_rules
WHERE user_id = $1 AND id = $2;
