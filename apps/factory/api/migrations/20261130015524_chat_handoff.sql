-- +goose Up
-- +goose StatementBegin
-- The task a chat was handed off to, and the runner that holds the task's
-- committed branch. New columns, so no backfill.
ALTER TABLE factory.chat_sessions
ADD COLUMN IF NOT EXISTS handoff_task_id UUID
REFERENCES factory.tasks (id) ON DELETE SET NULL;
ALTER TABLE factory.tasks
ADD COLUMN IF NOT EXISTS runner_id UUID
REFERENCES factory.runners (id) ON DELETE SET NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE factory.tasks DROP COLUMN IF EXISTS runner_id;
ALTER TABLE factory.chat_sessions DROP COLUMN IF EXISTS handoff_task_id;
-- +goose StatementEnd
