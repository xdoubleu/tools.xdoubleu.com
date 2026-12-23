-- +goose Up
-- +goose StatementBegin
-- The gates phase was reported but never stored. first_pr_ci is the first
-- settled CI verdict the poller read on the job's pull request. Both are NULL
-- for jobs before this existed; nothing recorded them, so no backfill.
ALTER TABLE factory.jobs
ADD COLUMN IF NOT EXISTS gates_seconds DOUBLE PRECISION,
ADD COLUMN IF NOT EXISTS first_pr_ci TEXT
CHECK (first_pr_ci IN ('passing', 'failing'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE factory.jobs
DROP COLUMN IF EXISTS gates_seconds,
DROP COLUMN IF EXISTS first_pr_ci;
-- +goose StatementEnd
