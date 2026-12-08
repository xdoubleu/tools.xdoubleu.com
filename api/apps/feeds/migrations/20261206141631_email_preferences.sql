-- +goose Up
-- +goose StatementBegin
-- A missing row means opted in; the daily email job creates a user's row
-- (with its unsubscribe token) the first time it considers them.
CREATE TABLE feeds.email_preferences (
    user_id TEXT PRIMARY KEY,
    daily_email BOOLEAN NOT NULL DEFAULT TRUE,
    unsubscribe_token TEXT NOT NULL UNIQUE,
    last_sent_on DATE
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE feeds.email_preferences;
-- +goose StatementEnd
