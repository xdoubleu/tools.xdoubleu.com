-- +goose Up
-- +goose StatementBegin
-- A repo can require a human code review before its agent PRs merge: the runner
-- then leaves auto-merge off. Off by default, so no backfill.
ALTER TABLE factory.repos
ADD COLUMN IF NOT EXISTS require_review BOOLEAN NOT NULL DEFAULT false;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE factory.repos DROP COLUMN IF EXISTS require_review;
-- +goose StatementEnd
