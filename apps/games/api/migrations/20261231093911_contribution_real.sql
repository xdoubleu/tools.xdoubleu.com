-- Older installations adopted games.steam_games with contribution stored as
-- VARCHAR; the queries now write it as REAL.
-- +goose Up
-- +goose StatementBegin
ALTER TABLE games.steam_games
    ALTER COLUMN contribution DROP DEFAULT;
ALTER TABLE games.steam_games
    ALTER COLUMN contribution TYPE REAL
        USING COALESCE(NULLIF(BTRIM(contribution::TEXT), '')::REAL, 0),
    ALTER COLUMN contribution SET DEFAULT 0,
    ALTER COLUMN contribution SET NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE games.steam_games
    ALTER COLUMN contribution DROP DEFAULT;
ALTER TABLE games.steam_games
    ALTER COLUMN contribution TYPE VARCHAR(255)
        USING contribution::TEXT,
    ALTER COLUMN contribution SET DEFAULT '',
    ALTER COLUMN contribution DROP NOT NULL;
-- +goose StatementEnd
