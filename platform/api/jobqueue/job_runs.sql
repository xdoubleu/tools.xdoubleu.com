-- For an app with a database of its own. The old server's same table is in
-- cmd/api/migrations/00005_observability.sql.
CREATE SCHEMA IF NOT EXISTS global;

CREATE TABLE IF NOT EXISTS global.job_runs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    job_id TEXT NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    duration_ms BIGINT NOT NULL,
    success BOOLEAN NOT NULL,
    error TEXT
);
CREATE INDEX IF NOT EXISTS idx_job_runs_job_id_started_at
ON global.job_runs (job_id, started_at DESC);
CREATE INDEX IF NOT EXISTS idx_job_runs_started_at
ON global.job_runs (started_at);
