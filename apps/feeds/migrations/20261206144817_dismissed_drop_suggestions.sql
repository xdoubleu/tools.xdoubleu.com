-- +goose Up
-- +goose StatementBegin
CREATE TABLE feeds.dismissed_drop_suggestions (
    user_id TEXT NOT NULL,
    feed_id UUID NOT NULL REFERENCES feeds.feeds (id) ON DELETE CASCADE,
    dismissed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, feed_id)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE feeds.dismissed_drop_suggestions;
-- +goose StatementEnd
