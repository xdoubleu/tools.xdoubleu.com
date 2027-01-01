-- +goose Up
-- +goose StatementBegin
ALTER TABLE todos.projects
ADD COLUMN IF NOT EXISTS locked BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE todos.projects
SET locked = TRUE
WHERE id = 'f0000000-0000-4000-8000-000000000001';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE todos.projects DROP COLUMN IF EXISTS locked;
-- +goose StatementEnd
