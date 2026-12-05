-- +goose Up
-- +goose StatementBegin
CREATE SCHEMA IF NOT EXISTS todos;

CREATE TABLE IF NOT EXISTS todos.projects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_user_id TEXT NOT NULL,
    name TEXT NOT NULL,
    color TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_projects_owner ON todos.projects (owner_user_id);

CREATE TABLE IF NOT EXISTS todos.labels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_user_id TEXT NOT NULL,
    name TEXT NOT NULL,
    color TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_labels_owner_name ON todos.labels (
    owner_user_id, lower(name)
);

CREATE TABLE IF NOT EXISTS todos.tasks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_user_id TEXT NOT NULL,
    project_id UUID REFERENCES todos.projects (id) ON DELETE SET NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    due_date DATE,
    priority INT NOT NULL DEFAULT 0 CHECK (priority BETWEEN 0 AND 4),
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_tasks_owner ON todos.tasks (
    owner_user_id, completed_at, due_date
);
-- A pre-existing todos.tasks from an earlier shape skips the CREATE above.
ALTER TABLE todos.tasks ADD COLUMN IF NOT EXISTS project_id UUID
REFERENCES todos.projects (id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_tasks_project ON todos.tasks (project_id);

CREATE TABLE IF NOT EXISTS todos.task_labels (
    task_id UUID NOT NULL REFERENCES todos.tasks (id) ON DELETE CASCADE,
    label_id UUID NOT NULL REFERENCES todos.labels (id) ON DELETE CASCADE,
    PRIMARY KEY (task_id, label_id)
);
CREATE INDEX IF NOT EXISTS idx_task_labels_label ON todos.task_labels (
    label_id
);

CREATE TABLE IF NOT EXISTS todos.subtasks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id UUID NOT NULL REFERENCES todos.tasks (id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    done BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_subtasks_task ON todos.subtasks (task_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP SCHEMA IF EXISTS todos CASCADE;
-- +goose StatementEnd
