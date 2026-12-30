-- The Steam account comes from Connections, so Games keeps no Steam id of its
-- own. No backfill is needed: the column is unread, and old IDs can no longer
-- be connected.
-- +goose Up
-- +goose StatementBegin
ALTER TABLE games.user_integrations DROP COLUMN steam_user_id;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE games.user_integrations ADD COLUMN steam_user_id TEXT;
-- +goose StatementEnd
