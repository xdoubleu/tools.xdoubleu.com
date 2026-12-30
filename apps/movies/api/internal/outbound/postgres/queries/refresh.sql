-- name: DeleteOrphanTitles :execrows
DELETE FROM movies.titles AS t
WHERE t.fetched_at < now() - INTERVAL '1 day'
    AND NOT EXISTS (
        SELECT 1
        FROM movies.user_titles AS ut
        WHERE ut.title_id = t.id
    );

-- name: DueTitles :many
SELECT
    t.media_type,
    t.tmdb_id
FROM movies.titles AS t
WHERE t.fetched_at < now() - INTERVAL '30 days'
    OR (t.fetched_at < now() - INTERVAL '20 hours'
        AND EXISTS (
            SELECT 1
            FROM movies.user_titles AS ut
            WHERE ut.title_id = t.id
                AND (ut.status IN ('want', 'watching')
                    OR (t.media_type = 'series' AND ut.status = 'watched'))
        ))
ORDER BY t.fetched_at, t.id;

-- name: ListProviders :many
SELECT
    provider_id,
    provider_name,
    logo_path,
    offer_type,
    display_priority
FROM movies.title_providers
WHERE title_id = $1
ORDER BY
    array_position(
        ARRAY['flatrate', 'free', 'ads', 'rent', 'buy'], offer_type
    ),
    display_priority,
    provider_name;
