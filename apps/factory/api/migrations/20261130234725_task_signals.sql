-- +goose Up
-- +goose StatementBegin
-- The source events a task fixes: a Sentry issue, a Dependabot/code-scanning/
-- secret-scanning alert. They are derived from the task's title, body and
-- comments, so an id mentioned only in a comment is tracked too. state is
-- 'open' until a closer records the close.
CREATE TABLE IF NOT EXISTS factory.task_signals (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id uuid NOT NULL REFERENCES factory.tasks (id) ON DELETE CASCADE,
    source text NOT NULL,
    external_id text NOT NULL,
    url text NOT NULL DEFAULT '',
    state text NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'closed')),
    closed_at timestamptz,
    closed_reason text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (task_id, source, external_id)
);

-- An open signal's task is how the sweep finds fixes that shipped without
-- closing their source event.
CREATE INDEX IF NOT EXISTS task_signals_open_idx
ON factory.task_signals (source, external_id) WHERE state = 'open';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS factory.task_signals;
-- +goose StatementEnd
