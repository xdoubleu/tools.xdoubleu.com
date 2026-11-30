-- +goose Up
-- +goose StatementBegin
-- The local branch a handed-off task's job continues on the pinned runner. New
-- column, so no backfill.
ALTER TABLE factory.tasks
ADD COLUMN IF NOT EXISTS runner_branch TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE factory.tasks DROP COLUMN IF EXISTS runner_branch;
-- +goose StatementEnd
