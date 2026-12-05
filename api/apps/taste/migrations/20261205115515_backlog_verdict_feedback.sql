-- +goose Up
-- +goose StatementBegin
-- title names the item in the profile feedback; removed_at is set when the
-- item left its app's backlog. Rows from before get an empty title, which the
-- next refresh fills, so no backfill.
ALTER TABLE taste.backlog_verdicts
    ADD COLUMN IF NOT EXISTS title TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS removed_at TIMESTAMPTZ;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE taste.backlog_verdicts
    DROP COLUMN IF EXISTS removed_at,
    DROP COLUMN IF EXISTS title;
-- +goose StatementEnd
