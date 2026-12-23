-- +goose Up
-- +goose StatementBegin
-- The user who reported the problem a task came from; NULL for every other
-- task, so no backfill. reporter_notified_at is set once they were told it
-- shipped.
ALTER TABLE factory.tasks
ADD COLUMN IF NOT EXISTS reporter_id TEXT,
ADD COLUMN IF NOT EXISTS reporter_notified_at TIMESTAMPTZ;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE factory.tasks
DROP COLUMN IF EXISTS reporter_id,
DROP COLUMN IF EXISTS reporter_notified_at;
-- +goose StatementEnd
