-- +goose Up
-- +goose StatementBegin
-- Every open same-repo pull request with auto-merge armed, as the poller last
-- read it, task-linked or not. A new table, so no backfill.
CREATE TABLE IF NOT EXISTS factory.lingering_pull_requests (
    url TEXT PRIMARY KEY,
    repo_id UUID NOT NULL REFERENCES factory.repos (id) ON DELETE CASCADE,
    number INT NOT NULL,
    branch TEXT NOT NULL,
    head_sha TEXT NOT NULL,
    -- Armed but stuck: conflicting, or ci-pass failed at head_sha.
    lingering BOOLEAN NOT NULL,
    reason TEXT NOT NULL DEFAULT ''
    CHECK (reason IN ('', 'conflicting', 'ci_failed')),
    -- The head at which a fix job already failed; kept across reads.
    failed_head_sha TEXT NOT NULL DEFAULT '',
    checked_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_lingering_pull_requests_repo
ON factory.lingering_pull_requests (repo_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS factory.lingering_pull_requests;
-- +goose StatementEnd
