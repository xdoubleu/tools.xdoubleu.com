-- +goose Up
-- +goose StatementBegin
-- A task can wait on an open pull request a job opened: it is parked until the
-- pull request merges, then the poll moves it on. The fields record what it
-- waits on so the poll can match and resume it.
ALTER TABLE factory.task_wait DROP CONSTRAINT IF EXISTS task_wait_kind_check;
ALTER TABLE factory.task_wait
ADD CONSTRAINT task_wait_kind_check CHECK (
    kind IN ('tasks', 'deploy', 'owner', 'pull_request')
);

ALTER TABLE factory.task_wait
ADD COLUMN IF NOT EXISTS pr_url text NOT NULL DEFAULT '',
ADD COLUMN IF NOT EXISTS branch text NOT NULL DEFAULT '',
ADD COLUMN IF NOT EXISTS head_sha text NOT NULL DEFAULT '',
ADD COLUMN IF NOT EXISTS resume_count integer NOT NULL DEFAULT 0,
ADD COLUMN IF NOT EXISTS parked_at timestamptz;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE factory.task_wait
DROP COLUMN IF EXISTS pr_url,
DROP COLUMN IF EXISTS branch,
DROP COLUMN IF EXISTS head_sha,
DROP COLUMN IF EXISTS resume_count,
DROP COLUMN IF EXISTS parked_at;

UPDATE factory.tasks
SET status = 'backlog'
WHERE
    status = 'waiting'
    AND id IN (
        SELECT task_id
        FROM factory.task_wait
        WHERE kind = 'pull_request'
    );

DELETE FROM factory.task_wait
WHERE kind = 'pull_request';

ALTER TABLE factory.task_wait DROP CONSTRAINT IF EXISTS task_wait_kind_check;
ALTER TABLE factory.task_wait
ADD CONSTRAINT task_wait_kind_check CHECK (
    kind IN ('tasks', 'deploy', 'owner')
);
-- +goose StatementEnd
