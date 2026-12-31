-- name: UpsertTitle :one
INSERT INTO movies.titles (
    media_type, tmdb_id, title, original_title, release_date, poster_path,
    overview, genres, runtime, season_count, watch_link, providers_fetched_at
)
VALUES (
    $1, $2, $3, $4, $5, $6, $7, coalesce($8::text[], '{}'::text[]), $9, $10,
    $11, now()
)
ON CONFLICT (media_type, tmdb_id) DO UPDATE SET
    title = excluded.title,
    original_title = excluded.original_title,
    release_date = excluded.release_date,
    poster_path = excluded.poster_path,
    overview = excluded.overview,
    genres = excluded.genres,
    runtime = excluded.runtime,
    season_count = excluded.season_count,
    watch_link = excluded.watch_link,
    providers_fetched_at = excluded.providers_fetched_at,
    fetched_at = now()
RETURNING id;

-- name: AddEntry :one
INSERT INTO movies.user_titles AS ut (user_id, title_id, status, watched_at)
SELECT
    $1::text AS user_id,
    t.id AS title_id,
    $3::text AS status,
    CASE
        WHEN $3::text = 'watched'
            AND t.media_type = 'movie'
            THEN ARRAY[
                CASE WHEN $4::boolean
                    THEN NULL
                    ELSE now()
                END
            ]::timestamptz[]
        ELSE '{}'::timestamptz[]
    END AS watched_at
FROM movies.titles AS t
WHERE t.id = $2
ON CONFLICT (user_id, title_id) DO UPDATE SET
    status = excluded.status,
    watched_at = CASE
        WHEN cardinality(ut.watched_at) = 0 THEN excluded.watched_at
        ELSE ut.watched_at
    END,
    updated_at = now()
RETURNING id;

-- name: SetStatus :execrows
UPDATE movies.user_titles AS ut
SET status = $3::text,
    watched_at = CASE
        WHEN $3::text = 'watched'
            AND t.media_type = 'movie'
            AND cardinality(ut.watched_at) = 0
            THEN ARRAY[
                CASE WHEN $4::boolean
                    THEN NULL
                    ELSE now()
                END
            ]::timestamptz[]
        ELSE ut.watched_at
    END,
    updated_at = now()
FROM movies.titles AS t
WHERE ut.id = $1 AND ut.user_id = $2 AND t.id = ut.title_id;

-- name: SetRating :execrows
UPDATE movies.user_titles
SET rating = $3, updated_at = now()
WHERE id = $1 AND user_id = $2;

-- name: DeleteEntry :execrows
DELETE FROM movies.user_titles
WHERE id = $1 AND user_id = $2;

-- name: GetEntry :one
SELECT
    ut.id,
    ut.user_id,
    ut.status,
    ut.rating,
    ut.watched_at,
    ut.added_at,
    ut.updated_at,
    t.id AS title_id,
    t.media_type,
    t.tmdb_id,
    t.title,
    t.original_title,
    t.release_date,
    t.poster_path,
    t.genres,
    t.runtime,
    t.season_count,
    t.overview,
    t.watch_link,
    (ut.status = 'watched' AND EXISTS (
        SELECT 1
        FROM movies.seasons AS s
        WHERE s.title_id = ut.title_id
            AND s.season_number > 0
            AND s.air_date <= current_date
            AND NOT EXISTS (
                SELECT 1
                FROM movies.user_seasons AS us
                WHERE us.user_title_id = ut.id
                    AND us.season_number = s.season_number
                    AND cardinality(us.watched_at) > 0
            )
    ))::boolean AS has_new_season,
    exists(
        SELECT 1
        FROM movies.title_providers AS tp
        INNER JOIN movies.user_settings AS us ON us.user_id = ut.user_id
        WHERE tp.title_id = ut.title_id
            AND tp.offer_type IN ('flatrate', 'free', 'ads')
            AND tp.provider_id = any(us.provider_ids)
    )::boolean AS on_my_services,
    (t.providers_fetched_at IS NOT NULL)::boolean AS providers_fetched
FROM movies.user_titles AS ut
INNER JOIN movies.titles AS t ON ut.title_id = t.id
WHERE ut.id = $1 AND ut.user_id = $2;

-- name: StatusesByKey :many
SELECT
    t.media_type,
    t.tmdb_id,
    ut.status
FROM unnest($2::text[]) WITH ORDINALITY AS k (media_type, ord)
INNER JOIN unnest($3::bigint[]) WITH ORDINALITY AS i (tmdb_id, ord)
    ON k.ord = i.ord
INNER JOIN movies.titles AS t
    ON k.media_type = t.media_type AND i.tmdb_id = t.tmdb_id
INNER JOIN movies.user_titles AS ut
    ON t.id = ut.title_id AND ut.user_id = $1;

-- name: EntryIDByKey :one
SELECT ut.id
FROM movies.user_titles AS ut
INNER JOIN movies.titles AS t ON ut.title_id = t.id
WHERE ut.user_id = $1 AND t.media_type = $2 AND t.tmdb_id = $3;

-- name: SharedOwners :many
SELECT DISTINCT user_id
FROM movies.user_titles
WHERE user_id LIKE 'family:%'
ORDER BY user_id;

-- name: ListEntries :many
SELECT
    ut.id,
    ut.user_id,
    ut.status,
    ut.rating,
    ut.watched_at,
    ut.added_at,
    ut.updated_at,
    t.id AS title_id,
    t.media_type,
    t.tmdb_id,
    t.title,
    t.original_title,
    t.release_date,
    t.poster_path,
    t.genres,
    t.runtime,
    t.season_count,
    (
        ut.status = 'watched' AND EXISTS (
            SELECT 1
            FROM movies.seasons AS s
            WHERE s.title_id = ut.title_id
                AND s.season_number > 0
                AND s.air_date <= current_date
                AND NOT EXISTS (
                    SELECT 1
                    FROM movies.user_seasons AS us
                    WHERE us.user_title_id = ut.id
                        AND us.season_number = s.season_number
                        AND cardinality(us.watched_at) > 0
                )
        )
    )::boolean AS has_new_season,
    exists(
        SELECT 1
        FROM movies.title_providers AS tp
        INNER JOIN movies.user_settings AS us ON us.user_id = ut.user_id
        WHERE tp.title_id = ut.title_id
            AND tp.offer_type IN ('flatrate', 'free', 'ads')
            AND tp.provider_id = any(us.provider_ids)
    )::boolean AS on_my_services
FROM movies.user_titles AS ut
INNER JOIN movies.titles AS t ON ut.title_id = t.id
WHERE ut.user_id = sqlc.arg('user_id')::text
    AND (sqlc.arg('status')::text = '' OR ut.status = sqlc.arg('status')::text)
    AND (
        sqlc.arg('media_type')::text = ''
        OR t.media_type = sqlc.arg('media_type')::text
    )
    AND (
        NOT sqlc.arg('new_season')::boolean
        OR (
            ut.status = 'watched' AND EXISTS (
                SELECT 1
                FROM movies.seasons AS s
                WHERE s.title_id = ut.title_id
                    AND s.season_number > 0
                    AND s.air_date <= current_date
                    AND NOT EXISTS (
                        SELECT 1
                        FROM movies.user_seasons AS us
                        WHERE us.user_title_id = ut.id
                            AND us.season_number = s.season_number
                            AND cardinality(us.watched_at) > 0
                    )
            )
        )
    )
    AND (
        NOT sqlc.arg('on_my_services')::boolean
        OR EXISTS (
            SELECT 1
            FROM movies.title_providers AS tp
            INNER JOIN movies.user_settings AS us ON us.user_id = ut.user_id
            WHERE tp.title_id = ut.title_id
                AND tp.offer_type IN ('flatrate', 'free', 'ads')
                AND tp.provider_id = any(us.provider_ids)
        )
    )
    AND (
        sqlc.arg('search')::text = ''
        OR strpos(lower(t.title), lower(sqlc.arg('search')::text)) > 0
    )
ORDER BY
    CASE WHEN sqlc.arg('sort')::text = 'title' THEN lower(t.title) END ASC,
    CASE WHEN sqlc.arg('sort')::text = 'release' THEN t.release_date END
        DESC NULLS LAST,
    CASE WHEN sqlc.arg('sort')::text = 'rating' THEN ut.rating END
        DESC NULLS LAST,
    CASE WHEN sqlc.arg('sort')::text = 'rating' THEN ut.added_at END DESC,
    CASE WHEN sqlc.arg('sort')::text = 'added' THEN ut.added_at END DESC,
    ut.id ASC
LIMIT sqlc.arg('limit')::int OFFSET sqlc.arg('offset')::int;
