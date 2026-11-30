-- +goose Up
-- +goose StatementBegin
ALTER TABLE polls.polls
ADD COLUMN IF NOT EXISTS closes_at TIMESTAMPTZ,
ADD COLUMN IF NOT EXISTS closed_at TIMESTAMPTZ;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE polls.polls
DROP COLUMN IF EXISTS closes_at,
DROP COLUMN IF EXISTS closed_at;
-- +goose StatementEnd
