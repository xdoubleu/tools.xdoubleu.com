-- +goose Up
-- +goose StatementBegin
-- The backfill keeps dismiss history: a dismissed signal replaces the flag.
-- Dated at the item's arrival, as the dismissal time was never recorded.
INSERT INTO feeds.item_signals (user_id, item_id, feed_id, topic, kind, at)
SELECT
    f.user_id,
    i.id,
    i.feed_id,
    lower(coalesce(i.categories[1], '')) AS topic,
    'dismissed' AS kind,
    i.created_at AS at
FROM feeds.items AS i
INNER JOIN feeds.feeds AS f ON i.feed_id = f.id
WHERE
    i.dismissed
    AND NOT EXISTS (
        SELECT 1 FROM feeds.item_signals AS s
        WHERE s.item_id = i.id AND s.kind = 'dismissed'
    );

ALTER TABLE feeds.items DROP COLUMN dismissed;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE feeds.items ADD COLUMN dismissed BOOLEAN NOT NULL DEFAULT false;

UPDATE feeds.items i SET dismissed = true
WHERE EXISTS (
    SELECT 1 FROM feeds.item_signals AS s
    WHERE s.item_id = i.id AND s.kind = 'dismissed'
);
-- +goose StatementEnd
