-- A wait overlays any status, so a legacy Waiting task moves to the stage it was
-- really in and keeps its wait row: a pull request wait is in review, an owner
-- wait needs the owner, a wait a session set itself resumes as work in
-- progress, any other task or deploy wait is Ready.
UPDATE tasks SET status = (
    SELECT CASE
        WHEN w.kind = 'pull_request' THEN 'in_review'
        WHEN w.kind = 'owner' THEN 'needs_you'
        WHEN w.set_by IN ('system:waiting', 'system:job-image') THEN 'in_progress'
        ELSE 'ready'
    END FROM task_wait w WHERE w.task_id = tasks.id
)
WHERE status = 'waiting' AND EXISTS (SELECT 1 FROM task_wait w WHERE w.task_id = tasks.id);
