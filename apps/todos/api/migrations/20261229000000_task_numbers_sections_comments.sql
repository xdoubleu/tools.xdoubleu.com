-- +goose Up
-- +goose StatementBegin
CREATE SEQUENCE IF NOT EXISTS todos.task_number_seq;

ALTER TABLE todos.tasks ADD COLUMN IF NOT EXISTS number BIGINT;
UPDATE todos.tasks AS t
SET number = numbered.n
FROM (
    SELECT
        id,
        nextval('todos.task_number_seq') AS n
    FROM (
        SELECT id
        FROM todos.tasks
        ORDER BY created_at, id
    ) AS ordered
) AS numbered
WHERE t.id = numbered.id AND t.number IS NULL;
ALTER TABLE todos.tasks
    ALTER COLUMN number SET DEFAULT nextval('todos.task_number_seq'),
    ALTER COLUMN number SET NOT NULL;
ALTER SEQUENCE todos.task_number_seq OWNED BY todos.tasks.number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_tasks_number ON todos.tasks (number);

CREATE TABLE IF NOT EXISTS todos.sections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_user_id TEXT NOT NULL,
    project_id UUID NOT NULL REFERENCES todos.projects (id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    position INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_sections_owner_project
    ON todos.sections (owner_user_id, project_id);

ALTER TABLE todos.tasks ADD COLUMN IF NOT EXISTS section_id UUID
REFERENCES todos.sections (id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_tasks_section ON todos.tasks (section_id);

CREATE TABLE IF NOT EXISTS todos.comments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_user_id TEXT NOT NULL,
    task_id UUID NOT NULL REFERENCES todos.tasks (id) ON DELETE CASCADE,
    author TEXT NOT NULL,
    body TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_comments_task
    ON todos.comments (task_id, created_at, id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS todos.comments;

DROP INDEX IF EXISTS todos.idx_tasks_section;
ALTER TABLE todos.tasks DROP COLUMN IF EXISTS section_id;

DROP INDEX IF EXISTS todos.idx_tasks_number;
ALTER TABLE todos.tasks DROP COLUMN IF EXISTS number;
DROP SEQUENCE IF EXISTS todos.task_number_seq;

DROP TABLE IF EXISTS todos.sections;
-- +goose StatementEnd
