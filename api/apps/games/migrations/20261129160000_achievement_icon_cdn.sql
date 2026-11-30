-- Achievement icons move off the legacy CDN path, which lacks newer icons.

-- +goose Up
-- +goose StatementBegin
UPDATE games.steam_achievements
SET
    icon_url = replace(
        icon_url,
        'https://steamcdn-a.akamaihd.net/steamcommunity/public/images/apps/',
        'https://shared.fastly.steamstatic.com/community_assets/images/apps/'
    )
WHERE icon_url LIKE 'https://steamcdn-a.akamaihd.net/steamcommunity/%';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- No-op: the new path serves every icon.
SELECT 1;
-- +goose StatementEnd
