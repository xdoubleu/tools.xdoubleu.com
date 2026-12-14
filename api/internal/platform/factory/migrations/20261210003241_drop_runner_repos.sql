-- +goose Up
-- +goose StatementBegin
-- Repos are configured on the board only; the runner no longer reports an
-- allowlist, so the stored copy has no meaning. Nothing to backfill.
ALTER TABLE factory.runners DROP COLUMN IF EXISTS repos;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE factory.runners ADD COLUMN repos text[];
-- +goose StatementEnd
