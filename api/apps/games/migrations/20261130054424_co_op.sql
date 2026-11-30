-- +goose Up
-- +goose StatementBegin
ALTER TABLE games.steam_games
ADD COLUMN co_op BOOLEAN NOT NULL DEFAULT FALSE;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE games.steam_games
DROP COLUMN co_op;
-- +goose StatementEnd
