-- +goose Up
-- +goose StatementBegin
ALTER TABLE feeds.email_preferences
    ADD COLUMN problem_email BOOLEAN NOT NULL DEFAULT TRUE;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE feeds.email_preferences DROP COLUMN problem_email;
-- +goose StatementEnd
