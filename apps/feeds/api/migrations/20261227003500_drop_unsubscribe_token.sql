-- +goose Up
-- +goose StatementBegin
-- The daily email is switched on and off in the app only.
ALTER TABLE feeds.email_preferences DROP COLUMN unsubscribe_token;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE feeds.email_preferences
ADD COLUMN unsubscribe_token TEXT NOT NULL UNIQUE
DEFAULT replace(gen_random_uuid()::TEXT, '-', '');
-- +goose StatementEnd
