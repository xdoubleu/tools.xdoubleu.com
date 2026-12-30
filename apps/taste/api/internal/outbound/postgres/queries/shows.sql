-- name: AddShow :one
INSERT INTO podcasts.shows
    (user_id, itunes_id, title, author, artwork_url, apple_url)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (user_id, itunes_id) DO UPDATE SET
    title = excluded.title,
    author = excluded.author,
    artwork_url = excluded.artwork_url,
    apple_url = excluded.apple_url
RETURNING id, user_id, itunes_id, title, author, artwork_url,
    apple_url, added_at;

-- name: ListShows :many
SELECT
id,
user_id,
itunes_id,
title,
author,
artwork_url,
    apple_url,
added_at
FROM podcasts.shows
WHERE user_id = $1
ORDER BY added_at DESC, id ASC;

-- name: FavouritedShows :many
SELECT itunes_id FROM podcasts.shows
WHERE user_id = $1 AND itunes_id = ANY($2::bigint[]);

-- name: RemoveShow :execrows
DELETE FROM podcasts.shows
WHERE id = $1 AND user_id = $2;
