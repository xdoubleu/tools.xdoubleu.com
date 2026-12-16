-- +goose Up
-- +goose StatementBegin
-- NULL means the repo is active. Nothing to backfill.
ALTER TABLE factory.repos ADD COLUMN archived_at timestamptz;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE factory.repos DROP COLUMN IF EXISTS archived_at;
-- +goose StatementEnd
