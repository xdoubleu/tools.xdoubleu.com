-- +goose Up
-- +goose StatementBegin
DROP TABLE IF EXISTS learningpaths.oauth_connections;
DROP TABLE IF EXISTS learningpaths.todoist_projects;

ALTER TABLE learningpaths.learning_paths
DROP COLUMN IF EXISTS todoist_project_id,
DROP COLUMN IF EXISTS todoist_section_id;

ALTER TABLE learningpaths.items
DROP COLUMN IF EXISTS todoist_task_id;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE learningpaths.items
ADD COLUMN IF NOT EXISTS todoist_task_id TEXT;

ALTER TABLE learningpaths.learning_paths
ADD COLUMN IF NOT EXISTS todoist_project_id TEXT,
ADD COLUMN IF NOT EXISTS todoist_section_id TEXT;

CREATE TABLE IF NOT EXISTS learningpaths.todoist_projects (
    user_id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS learningpaths.oauth_connections (
    user_id TEXT NOT NULL,
    provider TEXT NOT NULL CHECK (provider IN ('todoist')),
    access_token BYTEA NOT NULL,
    refresh_token BYTEA,
    expires_at TIMESTAMPTZ,
    connected_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    requested_scope TEXT,
    PRIMARY KEY (user_id, provider)
);
-- +goose StatementEnd
