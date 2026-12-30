-- +goose Up
-- +goose StatementBegin
-- Projects shared with a group are usable by everyone in it, and the Factory
-- board belongs to the Factory admins.
CREATE TABLE IF NOT EXISTS todos.project_shares (
    project_id UUID NOT NULL REFERENCES todos.projects (id) ON DELETE CASCADE,
    group_name TEXT NOT NULL,
    PRIMARY KEY (project_id, group_name)
);

INSERT INTO todos.project_shares (project_id, group_name)
VALUES ('f0000000-0000-4000-8000-000000000001', 'factory_admin')
ON CONFLICT DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS todos.project_shares;
-- +goose StatementEnd
