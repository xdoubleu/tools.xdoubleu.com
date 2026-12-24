-- +goose Up
-- +goose StatementBegin
-- The head a repair job was last queued at, apart from failed_head_sha, where
-- one failed. A new column, so no backfill.
ALTER TABLE factory.lingering_pull_requests
ADD COLUMN IF NOT EXISTS tried_head_sha TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE factory.lingering_pull_requests
DROP COLUMN IF EXISTS tried_head_sha;
-- +goose StatementEnd
