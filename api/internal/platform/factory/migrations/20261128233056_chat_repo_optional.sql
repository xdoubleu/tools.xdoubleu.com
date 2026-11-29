-- +goose Up
-- +goose StatementBegin
-- A chat may start with no repo and attach one later. Every existing row keeps
-- the repo it has, so nothing needs a backfill. The chat's job holds the runner
-- slot, so its repo is optional too.
ALTER TABLE factory.chat_sessions ALTER COLUMN repo_id DROP NOT NULL;
ALTER TABLE factory.jobs ALTER COLUMN repo_id DROP NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM factory.chat_sessions
WHERE repo_id IS NULL;
DELETE FROM factory.jobs
WHERE repo_id IS NULL;
ALTER TABLE factory.jobs ALTER COLUMN repo_id SET NOT NULL;
ALTER TABLE factory.chat_sessions ALTER COLUMN repo_id SET NOT NULL;
-- +goose StatementEnd
