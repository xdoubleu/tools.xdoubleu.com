-- +goose Up
-- +goose StatementBegin
-- A column between Backlog and Ready for tasks that wait on something, and the
-- record of what. No backfill: tasks parked before it keep their meaning.
ALTER TABLE factory.tasks DROP CONSTRAINT IF EXISTS tasks_status_check;
ALTER TABLE factory.tasks
ADD CONSTRAINT tasks_status_check CHECK (
    status IN (
        'backlog', 'waiting', 'ready', 'in_progress', 'in_review', 'needs_you',
        'testing', 'done'
    )
);

CREATE TABLE factory.task_wait (
    task_id uuid PRIMARY KEY REFERENCES factory.tasks (id) ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN ('tasks', 'deploy', 'owner')),
    task_numbers bigint[] NOT NULL DEFAULT '{}',
    text text NOT NULL,
    review_at timestamptz,
    set_by text NOT NULL,
    set_at timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS factory.task_wait;
UPDATE factory.tasks SET status = 'backlog'
WHERE status = 'waiting';
ALTER TABLE factory.tasks DROP CONSTRAINT IF EXISTS tasks_status_check;
ALTER TABLE factory.tasks
ADD CONSTRAINT tasks_status_check CHECK (
    status IN (
        'backlog', 'ready', 'in_progress', 'in_review', 'needs_you', 'testing',
        'done'
    )
);
-- +goose StatementEnd
