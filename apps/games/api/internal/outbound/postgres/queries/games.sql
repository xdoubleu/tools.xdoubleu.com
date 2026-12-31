-- name: GetProgressByDates :many
SELECT
value,
date
FROM games.progress
WHERE user_id = $1 AND date >= $2 AND date <= $3
ORDER BY date ASC;

-- name: GetLatestProgress :one
SELECT value
FROM games.progress
WHERE user_id = $1
ORDER BY date DESC
LIMIT 1;

-- name: GetLastProgressValueBefore :one
SELECT value
FROM games.progress
WHERE user_id = $1 AND date < $2::date
ORDER BY date DESC
LIMIT 1;

-- name: UpsertProgress :exec
INSERT INTO games.progress (user_id, date, value)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, date)
DO UPDATE SET value = $3;

-- name: GetAllGames :many
SELECT
id,
name,
is_delisted,
in_completion_average,
completion_rate,
       contribution::text AS contribution,
       playtime_forever,
       image_url,
       small_capsule_url,
       header_url,
last_synced_at,
favourite,
co_op,
last_played
FROM games.steam_games
WHERE user_id = $1;

-- name: GetAveragedGames :many
SELECT
id,
name,
is_delisted,
in_completion_average,
completion_rate,
       contribution::text AS contribution,
       playtime_forever,
       image_url,
       small_capsule_url,
       header_url,
last_synced_at,
favourite,
co_op,
last_played
FROM games.steam_games
WHERE user_id = $1
    AND in_completion_average = true
    AND (
        (sqlc.narg('co_op'))::boolean IS null
        OR co_op = (sqlc.narg('co_op'))::boolean
    );

-- name: GetAveragedGamesWithAchievements :many
SELECT
sg.id,
sg.name,
sg.is_delisted,
sg.in_completion_average,
       sg.completion_rate,
       sg.contribution::text AS contribution,
       sg.playtime_forever,
       sg.image_url,
sg.small_capsule_url,
sg.header_url,
       sg.last_synced_at,
sg.favourite,
sg.co_op,
sg.last_played
FROM games.steam_games AS sg
WHERE sg.user_id = $1
    AND sg.in_completion_average = true
    AND EXISTS (
        SELECT 1 FROM games.steam_achievements AS sa
        WHERE sa.game_id = sg.id AND sa.user_id = $1
    );

-- name: GetDelisted :many
SELECT
id,
name,
is_delisted,
in_completion_average,
completion_rate,
       contribution::text AS contribution,
       playtime_forever,
       image_url,
       small_capsule_url,
       header_url,
last_synced_at,
favourite,
co_op,
last_played
FROM games.steam_games
WHERE user_id = $1
    AND is_delisted = true
ORDER BY name;

-- name: GetBacklog :many
SELECT
sg.id,
sg.name,
sg.is_delisted,
sg.in_completion_average,
       sg.completion_rate,
       sg.contribution::text AS contribution,
       sg.playtime_forever,
       sg.image_url,
sg.small_capsule_url,
sg.header_url,
       sg.last_synced_at,
sg.favourite,
sg.co_op,
sg.last_played
FROM games.steam_games AS sg
WHERE sg.user_id = $1
    AND (sg.completion_rate)::float = 0
    AND sg.is_delisted = false
    AND EXISTS (
        SELECT 1 FROM games.steam_achievements AS sa
        WHERE sa.game_id = sg.id AND sa.user_id = $1
    )
ORDER BY sg.name;

-- name: GetInProgress :many
SELECT
sg.id,
sg.name,
sg.is_delisted,
sg.in_completion_average,
       sg.completion_rate,
       sg.contribution::text AS contribution,
       sg.playtime_forever,
       sg.image_url,
sg.small_capsule_url,
sg.header_url,
       sg.last_synced_at,
sg.favourite,
sg.co_op,
sg.last_played
FROM games.steam_games AS sg
WHERE sg.user_id = $1
    AND (sg.completion_rate)::float > 0
    AND sg.is_delisted = false
    AND (sg.completion_rate)::float < 100
    AND EXISTS (
        SELECT 1 FROM games.steam_achievements AS sa
        WHERE sa.game_id = sg.id AND sa.user_id = $1
    )
ORDER BY (sg.completion_rate)::float ASC, sg.name;

-- name: GetCompleted :many
SELECT
sg.id,
sg.name,
sg.is_delisted,
sg.in_completion_average,
       sg.completion_rate,
       sg.contribution::text AS contribution,
       sg.playtime_forever,
       sg.image_url,
sg.small_capsule_url,
sg.header_url,
       sg.last_synced_at,
sg.favourite,
sg.co_op,
sg.last_played
FROM games.steam_games AS sg
WHERE sg.user_id = $1
    AND sg.is_delisted = false
    AND (sg.completion_rate)::float >= 100
    AND EXISTS (
        SELECT 1 FROM games.steam_achievements AS sa
        WHERE sa.game_id = sg.id AND sa.user_id = $1
    )
ORDER BY (sg.completion_rate)::float ASC, sg.name;

-- name: GetRecentlyActiveGames :many
SELECT
id,
name,
completion_rate,
image_url,
small_capsule_url,
       header_url,
playtime_forever,
last_played
FROM games.steam_games
WHERE user_id = $1
    AND last_played IS NOT null
    AND is_delisted = false
ORDER BY last_played DESC
LIMIT $2;

-- name: UpsertGame :exec
INSERT INTO games.steam_games
    (id, user_id, name, is_delisted, in_completion_average,
     completion_rate, contribution, playtime_forever, image_url,
     small_capsule_url, header_url, last_synced_at, last_played)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NOW(), $12)
ON CONFLICT (id, user_id)
DO UPDATE SET name = $3, is_delisted = $4, in_completion_average = $5,
              completion_rate = $6, contribution = $7,
              playtime_forever = $8, image_url = $9,
              small_capsule_url = $10, header_url = $11,
              last_synced_at = NOW(), last_played = $12;

-- name: SetFavourite :execrows
UPDATE games.steam_games
SET favourite = $3
WHERE id = $1 AND user_id = $2;

-- name: SetCoOp :execrows
UPDATE games.steam_games
SET co_op = $3
WHERE id = $1 AND user_id = $2;

-- name: GetLastSyncedAt :one
SELECT MAX(last_synced_at)::timestamptz AS last_synced_at
FROM games.steam_games
WHERE user_id = $1;

-- name: GetAchievementsForGames :many
SELECT
game_id,
name,
display_name,
description,
icon_url,
       achieved,
unlock_time,
global_percent
FROM games.steam_achievements
WHERE game_id = ANY($1::bigint[]) AND user_id = $2;

-- name: GetGameByID :one
SELECT
id,
name,
is_delisted,
in_completion_average,
completion_rate,
       contribution::text AS contribution,
       playtime_forever,
       image_url,
       small_capsule_url,
       header_url,
last_synced_at,
favourite,
co_op,
last_played
FROM games.steam_games
WHERE id = $1 AND user_id = $2;

-- name: DeleteAchievements :exec
DELETE FROM games.steam_achievements
WHERE game_id = $1 AND user_id = $2;

-- name: UpsertAchievement :exec
INSERT INTO games.steam_achievements
    (name, display_name, description, icon_url, user_id, game_id,
     achieved, unlock_time, global_percent)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (name, user_id, game_id)
DO UPDATE SET display_name = $2, description = $3, icon_url = $4,
              achieved = $7, unlock_time = $8, global_percent = $9;

-- name: GetSeriesGames :many
SELECT
g.id,
g.name,
g.is_delisted,
g.in_completion_average,
       g.completion_rate,
       g.contribution::text AS contribution,
       g.playtime_forever,
       g.image_url,
g.small_capsule_url,
g.header_url,
       g.last_synced_at,
g.favourite,
g.co_op,
g.last_played,
       w.series_qid,
w.series_label,
w.position
FROM games.steam_games AS g
INNER JOIN games.wikidata_series AS w ON g.id = w.steam_app_id
WHERE g.user_id = $1 AND g.is_delisted = false AND w.series_qid <> '';

-- name: GetWishlist :many
SELECT
game_id,
name,
image_url,
small_capsule_url,
header_url,
       priority,
added_at
FROM games.steam_wishlist
WHERE user_id = $1
ORDER BY (priority = 0), priority, name;

-- name: DeleteWishlist :exec
DELETE FROM games.steam_wishlist
WHERE user_id = $1;

-- name: InsertWishlistItem :exec
INSERT INTO games.steam_wishlist
    (game_id, user_id, name, image_url, small_capsule_url,
     header_url, priority, added_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: SteamAppIDs :many
SELECT id AS steam_app_id FROM games.steam_games
UNION
SELECT game_id AS steam_app_id FROM games.steam_wishlist
ORDER BY steam_app_id;

-- name: GetWikidataSeries :one
SELECT
steam_app_id,
wikidata_qid,
series_qid,
series_label,
position
FROM games.wikidata_series
WHERE steam_app_id = $1;

-- name: GetWikidataGaps :many
SELECT
g.id,
g.name,
w.wikidata_qid,
w.series_qid,
w.series_label,
    CASE
        WHEN w.wikidata_qid = '' THEN 'no_item'
        WHEN w.series_qid = '' THEN 'no_series'
        ELSE 'no_position'
    END AS gap
FROM games.steam_games AS g
INNER JOIN games.wikidata_series AS w ON g.id = w.steam_app_id
WHERE g.user_id = $1
    AND (w.wikidata_qid = '' OR w.series_qid = '' OR w.position = '')
ORDER BY g.name, g.id;

-- name: UpsertWikidataSeries :exec
INSERT INTO games.wikidata_series
    (steam_app_id, wikidata_qid, series_qid, series_label, position, fetched_at)
SELECT
    ids.id,
    qids.qid,
    sqids.sqid,
    labels.label,
    positions.pos,
    sqlc.arg('fetched_at') AS fetched_at
FROM UNNEST(sqlc.arg('ids')::bigint[]) WITH ORDINALITY
    AS ids (id, ord)
INNER JOIN UNNEST(sqlc.arg('qids')::text[]) WITH ORDINALITY
    AS qids (qid, ord) ON ids.ord = qids.ord
INNER JOIN UNNEST(sqlc.arg('series_qids')::text[]) WITH ORDINALITY
    AS sqids (sqid, ord) ON ids.ord = sqids.ord
INNER JOIN UNNEST(sqlc.arg('labels')::text[]) WITH ORDINALITY
    AS labels (label, ord) ON ids.ord = labels.ord
INNER JOIN UNNEST(sqlc.arg('positions')::text[]) WITH ORDINALITY
    AS positions (pos, ord) ON ids.ord = positions.ord
ON CONFLICT (steam_app_id) DO UPDATE SET
    wikidata_qid = excluded.wikidata_qid,
    series_qid = excluded.series_qid,
    series_label = excluded.series_label,
    position = excluded.position,
    fetched_at = excluded.fetched_at;
