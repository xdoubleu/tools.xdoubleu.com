-- +goose Up
-- +goose StatementBegin
-- A routine is addressed by repo and name, so two repos can each have their own
-- with their own flag and interval. Every existing row already has one repo, so
-- nothing to backfill: each routine keeps its meaning in its repo.
ALTER TABLE factory.routines DROP CONSTRAINT IF EXISTS routines_pkey;
ALTER TABLE factory.routines ADD PRIMARY KEY (repo_id, name);

DROP INDEX IF EXISTS factory.idx_jobs_one_active_per_routine;
CREATE UNIQUE INDEX IF NOT EXISTS idx_jobs_one_active_per_routine
ON factory.jobs (repo_id, routine)
WHERE routine <> '' AND status IN ('queued', 'running');

DROP INDEX IF EXISTS factory.idx_jobs_routine;
CREATE INDEX IF NOT EXISTS idx_jobs_routine
ON factory.jobs (repo_id, routine, created_at DESC)
WHERE routine <> '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- A name in several repos can't be keyed by name alone again; keep the oldest.
DELETE FROM factory.routines AS r
USING factory.routines AS keep
WHERE
    r.name = keep.name
    AND (r.created_at, r.repo_id) > (keep.created_at, keep.repo_id);

DROP INDEX IF EXISTS factory.idx_jobs_routine;
CREATE INDEX IF NOT EXISTS idx_jobs_routine
ON factory.jobs (routine, created_at DESC)
WHERE routine <> '';

DROP INDEX IF EXISTS factory.idx_jobs_one_active_per_routine;
CREATE UNIQUE INDEX IF NOT EXISTS idx_jobs_one_active_per_routine
ON factory.jobs (routine)
WHERE routine <> '' AND status IN ('queued', 'running');

ALTER TABLE factory.routines DROP CONSTRAINT IF EXISTS routines_pkey;
ALTER TABLE factory.routines ADD PRIMARY KEY (name);
-- +goose StatementEnd
