-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS todos.webhooks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_user_id TEXT NOT NULL,
    project_id UUID NOT NULL REFERENCES todos.projects (id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    token_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_webhooks_owner_project
    ON todos.webhooks (owner_user_id, project_id);

ALTER TABLE todos.tasks ADD COLUMN IF NOT EXISTS webhook_id UUID
REFERENCES todos.webhooks (id) ON DELETE SET NULL;
ALTER TABLE todos.tasks ADD COLUMN IF NOT EXISTS external_id TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_tasks_webhook_external
    ON todos.tasks (webhook_id, external_id)
    WHERE webhook_id IS NOT NULL AND external_id <> '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS todos.idx_tasks_webhook_external;
ALTER TABLE todos.tasks DROP COLUMN IF EXISTS external_id;
ALTER TABLE todos.tasks DROP COLUMN IF EXISTS webhook_id;

DROP TABLE IF EXISTS todos.webhooks;
-- +goose StatementEnd
