-- +goose Up
-- +goose StatementBegin
-- Empty means the runner's jobs run (or it never reported). Nothing to backfill.
ALTER TABLE factory.runners ADD COLUMN jobs_off text NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE factory.runners DROP COLUMN IF EXISTS jobs_off;
-- +goose StatementEnd
