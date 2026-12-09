-- +goose Up
-- +goose StatementBegin
-- A wait is an overlay on any status, so a legacy Waiting task moves to the
-- stage it was really in and keeps its wait row: a pull request wait is in
-- review, an owner wait needs the owner, a wait a session set itself resumes
-- as work in progress, any other task or deploy wait is Ready.
UPDATE factory.tasks t
SET
    status = CASE
        WHEN w.kind = 'pull_request' THEN 'in_review'
        WHEN w.kind = 'owner' THEN 'needs_you'
        WHEN
            w.set_by IN ('system:waiting', 'system:job-image')
            THEN 'in_progress'
        ELSE 'ready'
    END
FROM factory.task_wait AS w
WHERE w.task_id = t.id AND t.status = 'waiting';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- The stage a wait was mapped from is not recorded; every task still holding a
-- wait row goes back to Waiting.
UPDATE factory.tasks t
SET status = 'waiting'
FROM factory.task_wait AS w
WHERE
    w.task_id = t.id
    AND t.status IN ('in_review', 'needs_you', 'in_progress', 'ready');
-- +goose StatementEnd
