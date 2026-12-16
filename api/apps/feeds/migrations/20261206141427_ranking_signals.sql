-- +goose Up
-- +goose StatementBegin
-- One row per open/read/dismiss of an item, the history the curated feed
-- ranks from. topic is the item's first category, lowercased ('' when none).
-- New table, so there is nothing to backfill.
CREATE TABLE feeds.item_signals (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id TEXT NOT NULL,
    item_id UUID NOT NULL REFERENCES feeds.items (id) ON DELETE CASCADE,
    feed_id UUID NOT NULL REFERENCES feeds.feeds (id) ON DELETE CASCADE,
    topic TEXT NOT NULL DEFAULT '',
    kind TEXT NOT NULL CHECK (kind IN ('opened', 'read', 'dismissed')),
    at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_item_signals_user_at ON feeds.item_signals (user_id, at DESC);
CREATE INDEX idx_item_signals_item ON feeds.item_signals (item_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE feeds.item_signals;
-- +goose StatementEnd
