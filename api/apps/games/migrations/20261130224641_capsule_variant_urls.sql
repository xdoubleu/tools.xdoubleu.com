-- Steam hashes each store asset separately, so the small capsule and header
-- can't be derived from the persisted 616 capsule URL. Store them beside
-- image_url; the next sync fills existing rows, and the web keeps using the
-- 616 capsule until it does.
-- +goose Up
-- +goose StatementBegin
ALTER TABLE games.steam_games
ADD COLUMN small_capsule_url TEXT NOT NULL DEFAULT '',
ADD COLUMN header_url TEXT NOT NULL DEFAULT '';

ALTER TABLE games.steam_wishlist
ADD COLUMN small_capsule_url TEXT NOT NULL DEFAULT '',
ADD COLUMN header_url TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE games.steam_wishlist
DROP COLUMN small_capsule_url,
DROP COLUMN header_url;

ALTER TABLE games.steam_games
DROP COLUMN small_capsule_url,
DROP COLUMN header_url;
-- +goose StatementEnd
