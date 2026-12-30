-- name: StatsTotals :one
WITH season_watches AS (
    SELECT
        ut.id AS user_title_id,
        us.watched_at
    FROM movies.user_titles AS ut
    INNER JOIN movies.user_seasons AS us ON ut.id = us.user_title_id
    INNER JOIN movies.seasons AS s
        ON ut.title_id = s.title_id AND us.season_number = s.season_number
    WHERE ut.user_id = $1 AND us.season_number > 0
        AND cardinality(us.watched_at) > 0
),

watched AS (
    SELECT
        ut.id,
        ut.status,
        t.media_type,
        t.genres
    FROM movies.user_titles AS ut
    INNER JOIN movies.titles AS t ON ut.title_id = t.id
    WHERE ut.user_id = $1 AND (
        (t.media_type = 'movie' AND cardinality(ut.watched_at) > 0)
        OR ut.id IN (SELECT sw.user_title_id FROM season_watches AS sw)
    )
)

SELECT
    (SELECT count(*) FROM watched
        WHERE watched.media_type = 'movie') AS movies_watched,
    (SELECT count(*)
        FROM movies.user_titles AS ut
        INNER JOIN movies.titles AS t ON ut.title_id = t.id
        WHERE ut.user_id = $1 AND t.media_type = 'series'
            AND ut.status = 'watched') AS series_watched,
    (SELECT count(*) FROM season_watches) AS seasons_watched;

-- name: MonthWatches :many
WITH season_watches AS (
    SELECT
        ut.id AS user_title_id,
        us.watched_at
    FROM movies.user_titles AS ut
    INNER JOIN movies.user_seasons AS us ON ut.id = us.user_title_id
    INNER JOIN movies.seasons AS s
        ON ut.title_id = s.title_id AND us.season_number = s.season_number
    WHERE ut.user_id = $1 AND us.season_number > 0
        AND cardinality(us.watched_at) > 0
),

months AS (
    SELECT generate_series(
        date_trunc('month', now() AT TIME ZONE $2::text)
        - interval '11 months',
        date_trunc('month', now() AT TIME ZONE $2::text),
        interval '1 month'
    ) AS m
),

movie_months AS (
    SELECT date_trunc('month', w AT TIME ZONE $2::text) AS m
    FROM movies.user_titles AS ut
    INNER JOIN movies.titles AS t
        ON ut.title_id = t.id AND t.media_type = 'movie'
    CROSS JOIN LATERAL unnest(ut.watched_at) AS w
    WHERE ut.user_id = $1 AND w IS NOT NULL
),

season_months AS (
    SELECT date_trunc('month', w AT TIME ZONE $2::text) AS m
    FROM season_watches
    CROSS JOIN LATERAL unnest(watched_at) AS w
    WHERE w IS NOT NULL
)

SELECT
    to_char(months.m, 'YYYY-MM') AS month,
    (SELECT count(*) FROM movie_months AS mm
        WHERE mm.m = months.m) AS movies,
    (SELECT count(*) FROM season_months AS sm
        WHERE sm.m = months.m) AS seasons
FROM months
ORDER BY months.m;

-- name: TopGenres :many
WITH season_watches AS (
    SELECT
        ut.id AS user_title_id,
        us.watched_at
    FROM movies.user_titles AS ut
    INNER JOIN movies.user_seasons AS us ON ut.id = us.user_title_id
    INNER JOIN movies.seasons AS s
        ON ut.title_id = s.title_id AND us.season_number = s.season_number
    WHERE ut.user_id = $1 AND us.season_number > 0
        AND cardinality(us.watched_at) > 0
),

watched AS (
    SELECT
        ut.id,
        ut.status,
        t.media_type,
        t.genres
    FROM movies.user_titles AS ut
    INNER JOIN movies.titles AS t ON ut.title_id = t.id
    WHERE ut.user_id = $1 AND (
        (t.media_type = 'movie' AND cardinality(ut.watched_at) > 0)
        OR ut.id IN (SELECT sw.user_title_id FROM season_watches AS sw)
    )
)

SELECT
    g::text AS genre,
    count(*) AS count
FROM watched
CROSS JOIN LATERAL unnest(genres) AS g
GROUP BY g
ORDER BY count(*) DESC, g::text
LIMIT $2;

-- name: RatingCounts :many
SELECT
    rating,
    count(*) AS count
FROM movies.user_titles
WHERE user_id = $1 AND rating IS NOT NULL
GROUP BY rating;
