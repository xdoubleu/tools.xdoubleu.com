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

-- name: DeleteTitleProviders :exec
DELETE FROM movies.title_providers
WHERE title_id = sqlc.arg('title_id')::UUID;

-- name: InsertTitleProviders :exec
INSERT INTO movies.title_providers
    (title_id, offer_type, provider_id, provider_name, logo_path,
     display_priority)
SELECT
    sqlc.arg('title_id')::UUID AS title_id,
    offer_type,
    provider_id,
    provider_name,
    logo_path,
    display_priority
FROM unnest(sqlc.arg('offer_types')::TEXT[]) WITH ORDINALITY
    AS o (offer_type, ord)
INNER JOIN unnest(sqlc.arg('provider_ids')::BIGINT[]) WITH ORDINALITY
    AS i (provider_id, ord) ON o.ord = i.ord
INNER JOIN unnest(sqlc.arg('provider_names')::TEXT[]) WITH ORDINALITY
    AS n (provider_name, ord) ON o.ord = n.ord
INNER JOIN unnest(sqlc.arg('logo_paths')::TEXT[]) WITH ORDINALITY
    AS l (logo_path, ord) ON o.ord = l.ord
INNER JOIN unnest(sqlc.arg('display_priorities')::INT[]) WITH ORDINALITY
    AS d (display_priority, ord) ON o.ord = d.ord
ON CONFLICT DO NOTHING;
