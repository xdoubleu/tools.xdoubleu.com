-- +goose Up
-- +goose StatementBegin
-- The factory board belongs to the service, not to the owner's personal account.
INSERT INTO todos.projects (id, owner_user_id, name, color)
VALUES (
    'f0000000-0000-4000-8000-000000000001', 'system:factory', 'Factory', ''
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO todos.sections (id, owner_user_id, project_id, name, position)
VALUES
    ('f0000000-0000-4000-8000-000000000101', 'system:factory',
     'f0000000-0000-4000-8000-000000000001', 'Backlog', 0),
    ('f0000000-0000-4000-8000-000000000102', 'system:factory',
     'f0000000-0000-4000-8000-000000000001', 'Ready', 1),
    ('f0000000-0000-4000-8000-000000000103', 'system:factory',
     'f0000000-0000-4000-8000-000000000001', 'In progress', 2),
    ('f0000000-0000-4000-8000-000000000104', 'system:factory',
     'f0000000-0000-4000-8000-000000000001', 'In review', 3),
    ('f0000000-0000-4000-8000-000000000105', 'system:factory',
     'f0000000-0000-4000-8000-000000000001', 'Needs you', 4),
    ('f0000000-0000-4000-8000-000000000106', 'system:factory',
     'f0000000-0000-4000-8000-000000000001', 'Testing', 5),
    ('f0000000-0000-4000-8000-000000000107', 'system:factory',
     'f0000000-0000-4000-8000-000000000001', 'Done', 6)
ON CONFLICT (id) DO NOTHING;

INSERT INTO todos.webhooks (id, owner_user_id, project_id, name)
VALUES (
    'f0000000-0000-4000-8000-000000000201', 'system:factory',
    'f0000000-0000-4000-8000-000000000001', 'Alerts'
)
ON CONFLICT (id) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM todos.webhooks WHERE owner_user_id = 'system:factory';
DELETE FROM todos.tasks WHERE owner_user_id = 'system:factory';
DELETE FROM todos.sections WHERE owner_user_id = 'system:factory';
DELETE FROM todos.projects WHERE owner_user_id = 'system:factory';
DELETE FROM todos.labels WHERE owner_user_id = 'system:factory';
-- +goose StatementEnd
