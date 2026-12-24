-- +goose Up
-- +goose StatementBegin
-- The factory chat is removed (T-1418). Chat history is deleted for good, with
-- the chat jobs and the pin a hand-off put on its task.
DROP TABLE IF EXISTS factory.chat_events;
DROP TABLE IF EXISTS factory.chat_sessions;
DELETE FROM factory.jobs
WHERE kind = 'chat';
ALTER TABLE factory.jobs DROP COLUMN IF EXISTS kind;
ALTER TABLE factory.tasks
DROP COLUMN IF EXISTS runner_id,
DROP COLUMN IF EXISTS runner_branch;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- The data is gone; only the columns come back.
ALTER TABLE factory.jobs
ADD COLUMN IF NOT EXISTS kind TEXT NOT NULL DEFAULT 'task';
ALTER TABLE factory.tasks
ADD COLUMN IF NOT EXISTS runner_id UUID,
ADD COLUMN IF NOT EXISTS runner_branch TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd
