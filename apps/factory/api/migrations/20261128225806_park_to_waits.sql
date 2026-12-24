-- +goose Up
-- +goose StatementBegin
-- Backlog tasks parked on other tasks (waiting_on) and tasks parked for a new
-- job image (the waiting-on-sandbox label) become Waiting tasks with a tasks
-- wait. The sandbox task comes from the park comment; a task whose comment is
-- gone only loses the label, and an in-progress one goes to Backlog.
INSERT INTO factory.task_wait (task_id, kind, task_numbers, text, set_by)
SELECT
    t.id AS task_id,
    'tasks' AS kind,
    t.waiting_on AS task_numbers,
    'Waiting on ' || (
        SELECT string_agg('T-' || n, ', ' ORDER BY n)
        FROM unnest(t.waiting_on) AS n
    ) AS text,
    'system:waiting' AS set_by
FROM factory.tasks AS t
WHERE t.status = 'backlog' AND cardinality(t.waiting_on) > 0;

INSERT INTO factory.task_wait (task_id, kind, task_numbers, text, set_by)
WITH parked AS (
    SELECT
        t.id,
        (
            SELECT (regexp_match(c.body, 'on sandbox task T-([0-9]+)'))[1]
            FROM factory.task_comments AS c
            WHERE c.task_id = t.id AND c.body ~ 'on sandbox task T-[0-9]+'
            ORDER BY c.created_at DESC
            LIMIT 1
        )::bigint AS sandbox
    FROM factory.tasks AS t
    WHERE
        'waiting-on-sandbox' = any(t.labels)
        AND t.status IN ('backlog', 'in_progress')
)

SELECT
    p.id AS task_id,
    'tasks' AS kind,
    ARRAY[p.sandbox] AS task_numbers,
    'Waiting on T-' || p.sandbox AS text,
    'system:job-image' AS set_by
FROM parked AS p
WHERE p.sandbox IS NOT NULL
ON CONFLICT (task_id) DO NOTHING;

UPDATE factory.tasks SET status = 'waiting', updated_at = now()
WHERE
    id IN (SELECT task_id FROM factory.task_wait)
    AND status IN ('backlog', 'in_progress');

UPDATE factory.tasks SET status = 'backlog', updated_at = now()
WHERE 'waiting-on-sandbox' = any(labels) AND status = 'in_progress';

UPDATE factory.tasks SET labels = array_remove(labels, 'waiting-on-sandbox')
WHERE 'waiting-on-sandbox' = any(labels);

ALTER TABLE factory.tasks DROP COLUMN IF EXISTS waiting_on;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE factory.tasks
ADD COLUMN IF NOT EXISTS waiting_on bigint[] NOT NULL DEFAULT '{}';
-- +goose StatementEnd
