-- name: SetBookSeries :exec
UPDATE books.books
SET series_name = sqlc.arg('series_name'),
    series_position = sqlc.arg('series_position'),
    series_total = sqlc.arg('series_total'),
    series_position_end = sqlc.arg('series_position_end'),
    updated_at = now()
WHERE id = sqlc.arg('book_id');

-- name: SetSeriesTotals :exec
UPDATE books.books b
SET series_total = t.total
FROM unnest(sqlc.arg('names')::text[]) WITH ORDINALITY AS n (name, ord)
INNER JOIN unnest(sqlc.arg('totals')::int[]) WITH ORDINALITY AS t (total, ord)
    ON n.ord = t.ord
WHERE b.series_name = n.name
  AND b.series_total IS DISTINCT FROM t.total;

-- name: ListUserBooksInSeriesNames :many
SELECT
sqlc.embed(ub), -- noqa: AL03
sqlc.embed(b) -- noqa: AL03
FROM books.user_books AS ub
INNER JOIN books.books AS b ON ub.book_id = b.id
WHERE ub.user_id = sqlc.arg('user_id')
  AND b.series_name = any(sqlc.arg('names')::text[])
ORDER BY b.series_position NULLS LAST, b.title;

-- name: ListUserBooksInSeries :many
SELECT
sqlc.embed(ub), -- noqa: AL03
sqlc.embed(b) -- noqa: AL03
FROM books.user_books AS ub
INNER JOIN books.books AS b ON ub.book_id = b.id
WHERE ub.user_id = sqlc.arg('user_id') AND b.series_name = sqlc.arg('name')
ORDER BY b.series_position NULLS LAST, b.title;

-- name: ApplySeriesBackfill :exec
UPDATE books.books b
SET series_name = t.name,
    series_position = t.position,
    series_total = t.total,
    series_position_end = t.position_end,
    updated_at = now()
FROM jsonb_to_recordset(sqlc.arg('series')::jsonb)
    AS t (id uuid, name text, position float8, position_end float8, total int)
WHERE b.id = t.id;

-- name: MarkSeriesChecked :exec
UPDATE books.books
SET series_checked_at = now()
WHERE id = any(sqlc.arg('ids')::uuid[]);

-- name: ListBooksForSeriesBackfill :many
SELECT
id,
isbn13
FROM books.books
WHERE series_name IS NULL
  AND series_checked_at IS NULL
  AND isbn13 IS NOT NULL AND isbn13 <> ''
ORDER BY created_at
LIMIT sqlc.arg('limit_value');

-- name: SetBookTitle :exec
UPDATE books.books
SET title = sqlc.arg('title'), updated_at = now()
WHERE id = sqlc.arg('book_id');

-- name: ListBooksForWikidataSeries :many
SELECT
id,
title,
authors,
isbn13
FROM books.books
WHERE wikidata_checked_at IS NULL
   OR wikidata_checked_at < sqlc.arg('stale_before')
ORDER BY wikidata_checked_at NULLS FIRST, created_at
LIMIT sqlc.arg('limit_value');

-- name: SetWikidataSeries :exec
UPDATE books.books
SET wikidata_series_name = sqlc.arg('series_name'),
    wikidata_series_position = sqlc.arg('series_position'),
    wikidata_checked_at = now()
WHERE id = sqlc.arg('book_id');

-- name: ListSeriesSources :many
SELECT
b.id,
b.title,
b.authors,
b.isbn13,
       b.series_name,
b.series_position,
       b.wikidata_series_name,
b.wikidata_series_position,
       b.wikidata_checked_at
FROM books.user_books AS ub
INNER JOIN books.books AS b ON ub.book_id = b.id
WHERE ub.user_id = sqlc.arg('user_id')
ORDER BY b.title;

-- name: GetSeriesSources :one
SELECT
id,
title,
authors,
isbn13,
       series_name,
series_position,
       wikidata_series_name,
wikidata_series_position,
       wikidata_checked_at
FROM books.books
WHERE id = sqlc.arg('book_id');

-- name: AddSeriesEntry :exec
INSERT INTO books.series_entries (user_id, name)
VALUES (sqlc.arg('user_id'), sqlc.arg('name'))
ON CONFLICT (user_id, name) DO NOTHING;

-- name: DropSeries :exec
INSERT INTO books.series_entries (user_id, name, dropped)
VALUES (sqlc.arg('user_id'), sqlc.arg('name'), TRUE)
ON CONFLICT (user_id, name) DO UPDATE SET dropped = TRUE;

-- name: UndoDropSeries :execrows
UPDATE books.series_entries
SET dropped = FALSE
WHERE user_id = sqlc.arg('user_id') AND name = sqlc.arg('name');

-- name: SetSeriesNotASeries :exec
INSERT INTO books.series_entries (user_id, name, not_a_series)
VALUES (sqlc.arg('user_id'), sqlc.arg('name'), TRUE)
ON CONFLICT (user_id, name) DO UPDATE SET not_a_series = TRUE;

-- name: ClearSeriesNotASeries :execrows
UPDATE books.series_entries
SET not_a_series = FALSE
WHERE user_id = sqlc.arg('user_id') AND name = sqlc.arg('name');

-- name: DeleteClearedSeriesEntry :exec
DELETE FROM books.series_entries
WHERE user_id = sqlc.arg('user_id')
  AND name = sqlc.arg('name')
  AND NOT dropped;

-- name: ListSeriesEntries :many
SELECT
name,
dropped,
not_a_series
FROM books.series_entries
WHERE user_id = sqlc.arg('user_id')
ORDER BY name;

-- name: ListStartedSeriesNames :many
SELECT DISTINCT b.series_name
FROM books.user_books AS ub
INNER JOIN books.books AS b ON ub.book_id = b.id
WHERE ub.user_id = sqlc.arg('user_id')
  AND b.series_name IS NOT NULL
  AND ub.status IN ('read', 'currently-reading')
ORDER BY b.series_name;
