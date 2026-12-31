-- +goose Up
-- +goose StatementBegin
DROP TABLE IF EXISTS connections.channels;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS connections.channels (
    -- The type of message.
    topic TEXT PRIMARY KEY,
    channel_id TEXT NOT NULL,
    -- The Pocket ID user ID.
    chosen_by TEXT NOT NULL,
    chosen_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- +goose StatementEnd
