-- +goose Up
-- +goose StatementBegin
ALTER TABLE todos.tasks
ADD COLUMN IF NOT EXISTS deadline DATE,
ADD COLUMN IF NOT EXISTS recur_rule TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE todos.tasks
DROP COLUMN IF EXISTS deadline,
DROP COLUMN IF EXISTS recur_rule;
-- +goose StatementEnd
