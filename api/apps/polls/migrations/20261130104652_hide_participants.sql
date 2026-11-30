-- +goose Up
-- +goose StatementBegin
ALTER TABLE polls.polls
ADD COLUMN IF NOT EXISTS hide_participants BOOLEAN NOT NULL DEFAULT false;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE polls.polls DROP COLUMN IF EXISTS hide_participants;
-- +goose StatementEnd
