-- name: ListSeasons :many
SELECT
    s.season_number,
    s.name,
    s.air_date,
    s.episode_count,
    coalesce(us.watched_at, '{}') AS watched_at
FROM movies.seasons AS s
INNER JOIN movies.user_titles AS ut ON s.title_id = ut.title_id
LEFT JOIN movies.user_seasons AS us
    ON us.user_title_id = ut.id -- noqa: ST09
        AND s.season_number = us.season_number
WHERE ut.id = $1 AND ut.user_id = $2
ORDER BY s.season_number;

-- name: DeleteSeasonWatch :exec
DELETE FROM movies.user_seasons AS us
USING movies.user_titles AS ut
WHERE us.user_title_id = ut.id AND ut.id = $1 AND ut.user_id = $2
    AND us.season_number = $3;

-- name: SetSeasonWatchedAt :execrows
INSERT INTO movies.user_seasons (user_title_id, season_number, watched_at)
SELECT
    ut.id AS user_title_id,
    $3::integer AS season_number,
    $4::timestamptz[] AS watched_at
FROM movies.user_titles AS ut
WHERE ut.id = $1 AND ut.user_id = $2
ON CONFLICT (user_title_id, season_number) DO UPDATE SET
    watched_at = excluded.watched_at;

-- name: SetWatchedAt :execrows
UPDATE movies.user_titles
SET watched_at = $3, updated_at = now()
WHERE id = $1 AND user_id = $2;

-- name: SeasonWatchSummaries :many
SELECT
    us.user_title_id,
    max(w.at)::timestamptz AS max_at,
    bool_or(cardinality(us.watched_at) > 1)::boolean AS rewatched
FROM movies.user_seasons AS us
INNER JOIN movies.user_titles AS ut ON ut.id = us.user_title_id -- noqa: ST09
LEFT JOIN LATERAL unnest(us.watched_at) AS w (at) ON TRUE
WHERE ut.user_id = $1 AND us.season_number > 0
GROUP BY us.user_title_id;

-- name: DeleteSeasons :exec
DELETE FROM movies.seasons
WHERE title_id = sqlc.arg('title_id')::uuid
    AND season_number <> all(sqlc.arg('season_numbers')::int[]);

-- name: UpsertSeason :exec
INSERT INTO movies.seasons
    (title_id, season_number, name, air_date, episode_count)
VALUES (
    sqlc.arg('title_id')::uuid,
    sqlc.arg('season_number')::int,
    sqlc.arg('name')::text,
    sqlc.arg('air_date')::date,
    sqlc.arg('episode_count')::int
)
ON CONFLICT (title_id, season_number) DO UPDATE SET
    name = excluded.name,
    air_date = excluded.air_date,
    episode_count = excluded.episode_count;
