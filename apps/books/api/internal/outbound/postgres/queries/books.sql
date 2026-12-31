-- name: UpsertBook :one
INSERT INTO books.books
    (title, authors, isbn13, cover_url, description, page_count,
     metadata_source, source_url,
     series_name, series_position, series_total, series_position_end)
VALUES (
    sqlc.arg('title'),
    sqlc.arg('authors'),
    sqlc.arg('isbn13'),
    sqlc.arg('cover_url'),
    sqlc.arg('description'),
    sqlc.arg('page_count'),
    sqlc.arg('metadata_source'),
    sqlc.arg('source_url'),
    sqlc.arg('series_name'),
    sqlc.arg('series_position'),
    sqlc.arg('series_total'),
    sqlc.arg('series_position_end')
)
ON CONFLICT (isbn13) WHERE isbn13 IS NOT NULL
DO UPDATE SET
    title = COALESCE(NULLIF(books.books.title, ''), excluded.title),
    authors = CASE WHEN CARDINALITY(books.books.authors) > 0
                   THEN books.books.authors ELSE excluded.authors END,
    cover_url = COALESCE(books.books.cover_url, excluded.cover_url),
    description = COALESCE(books.books.description, excluded.description),
    page_count = COALESCE(books.books.page_count, excluded.page_count),
    metadata_source = COALESCE(
        books.books.metadata_source, excluded.metadata_source
    ),
    series_position = CASE WHEN books.books.series_name IS NULL
        THEN excluded.series_position ELSE books.books.series_position END,
    series_position_end = CASE WHEN books.books.series_name IS NULL
        THEN excluded.series_position_end
        ELSE books.books.series_position_end END,
    series_total = CASE WHEN books.books.series_name IS NULL
        THEN excluded.series_total ELSE books.books.series_total END,
    series_name = COALESCE(books.books.series_name, excluded.series_name),
    updated_at = NOW()
RETURNING *;

-- name: FindBookByTitleAndAuthor :one
SELECT sqlc.embed(b)
FROM books.books AS b
WHERE b.title = sqlc.arg('title')
  AND sqlc.arg('author')::text = ANY(b.authors)
LIMIT 1; -- noqa: AM09

-- name: GetBookByID :one
SELECT sqlc.embed(b)
FROM books.books AS b
WHERE b.id = sqlc.arg('book_id');

-- name: GetCatalogBookByISBN13 :one
SELECT sqlc.embed(b)
FROM books.books AS b
WHERE b.isbn13 = sqlc.arg('isbn13');

-- name: UpdateBookByID :exec
UPDATE books.books
SET
    title = sqlc.arg('title'),
    authors = sqlc.arg('authors'),
    isbn13 = sqlc.arg('isbn13'),
    cover_url = sqlc.arg('cover_url'),
    description = sqlc.arg('description'),
    page_count = sqlc.arg('page_count'),
    source_url = COALESCE(sqlc.arg('source_url'), source_url),
    series_name = sqlc.arg('series_name'),
    series_position = sqlc.arg('series_position'),
    series_total = sqlc.arg('series_total'),
    series_position_end = sqlc.arg('series_position_end'),
    updated_at = NOW()
WHERE id = sqlc.arg('book_id');

-- name: DeleteOrphanedBook :execrows
DELETE FROM books.books b
WHERE b.id = sqlc.arg('book_id')
  AND NOT EXISTS (
      SELECT 1 FROM books.user_books AS ub
      WHERE ub.book_id = sqlc.arg('book_id')
  );

-- name: UpsertUserBook :exec
INSERT INTO books.user_books
    (user_id, book_id, status, tags, shelf_positions,
     rating, finished_at, added_at)
VALUES (
    sqlc.arg('user_id'),
    sqlc.arg('book_id'),
    sqlc.arg('status'),
    sqlc.arg('tags'),
    sqlc.arg('shelf_positions'),
    sqlc.arg('rating'),
    sqlc.arg('finished_at'),
    COALESCE(sqlc.arg('added_at'), NOW())
)
ON CONFLICT (user_id, book_id) DO UPDATE SET
    status = excluded.status,
    tags = excluded.tags,
    shelf_positions = excluded.shelf_positions,
    rating = COALESCE(excluded.rating, books.user_books.rating),
    finished_at = excluded.finished_at,
    updated_at = NOW();

-- name: UpsertBatchUserBook :exec
INSERT INTO books.user_books
    (user_id, book_id, status, tags, shelf_positions,
     rating, finished_at, added_at)
VALUES (
    sqlc.arg('user_id'),
    sqlc.arg('book_id'),
    sqlc.arg('status'),
    sqlc.arg('tags'),
    sqlc.arg('shelf_positions'),
    sqlc.arg('rating'),
    sqlc.arg('finished_at'),
    COALESCE(sqlc.arg('added_at'), NOW())
)
ON CONFLICT (user_id, book_id) DO UPDATE SET
    status = excluded.status,
    tags = excluded.tags,
    shelf_positions = excluded.shelf_positions,
    rating = COALESCE(excluded.rating, books.user_books.rating),
    finished_at = excluded.finished_at,
    added_at = COALESCE(books.user_books.added_at, excluded.added_at),
    updated_at = NOW();

-- name: UpdateUserBookAddedAt :exec
UPDATE books.user_books SET added_at = sqlc.arg('added_at')
WHERE user_id = sqlc.arg('user_id') AND book_id = sqlc.arg('book_id');

-- name: GetUserBooksByStatus :many
SELECT
sqlc.embed(ub), -- noqa: AL03
sqlc.embed(b) -- noqa: AL03
FROM books.user_books AS ub
INNER JOIN books.books AS b ON ub.book_id = b.id
WHERE ub.user_id = sqlc.arg('user_id') AND ub.status = sqlc.arg('status')
ORDER BY b.title;

-- name: GetLibrary :many
SELECT
sqlc.embed(ub), -- noqa: AL03
sqlc.embed(b) -- noqa: AL03
FROM books.user_books AS ub
INNER JOIN books.books AS b ON ub.book_id = b.id
WHERE ub.user_id = sqlc.arg('user_id')
ORDER BY b.title;

-- name: GetFinishedDates :many
SELECT UNNEST(ub.finished_at)::timestamptz AS finished_date
FROM books.user_books AS ub
WHERE ub.user_id = sqlc.arg('user_id') AND ub.status = 'read'
ORDER BY finished_date;

-- name: UpsertBatchBook :one
INSERT INTO books.books
    (title, authors, isbn13, cover_url, description, page_count)
VALUES (
    sqlc.arg('title'),
    sqlc.arg('authors'),
    sqlc.arg('isbn13'),
    sqlc.arg('cover_url'),
    sqlc.arg('description'),
    sqlc.arg('page_count')
)
ON CONFLICT (isbn13) WHERE isbn13 IS NOT NULL
DO UPDATE SET
    title = COALESCE(NULLIF(books.books.title, ''), excluded.title),
    authors = CASE WHEN CARDINALITY(books.books.authors) > 0
                   THEN books.books.authors ELSE excluded.authors END,
    cover_url = COALESCE(books.books.cover_url, excluded.cover_url),
    description = COALESCE(books.books.description, excluded.description),
    page_count = COALESCE(books.books.page_count, excluded.page_count),
    updated_at = NOW()
RETURNING id;

-- name: GetUserBook :one
SELECT
sqlc.embed(ub), -- noqa: AL03
sqlc.embed(b) -- noqa: AL03
FROM books.user_books AS ub
INNER JOIN books.books AS b ON ub.book_id = b.id
WHERE ub.user_id = sqlc.arg('user_id') AND ub.book_id = sqlc.arg('book_id');

-- name: SearchLibrary :many
SELECT
sqlc.embed(ub), -- noqa: AL03
sqlc.embed(b) -- noqa: AL03
FROM books.user_books AS ub
INNER JOIN books.books AS b ON ub.book_id = b.id
WHERE ub.user_id = sqlc.arg('user_id')
  AND (
        SELECT BOOL_AND(
            b.title ILIKE '%' || t || '%'
            OR EXISTS (
                SELECT 1 FROM UNNEST(b.authors) AS a
                WHERE a ILIKE '%' || t || '%'
            )
        )
        FROM UNNEST(sqlc.arg('tokens')::text[]) AS t
  )
ORDER BY b.title, b.id
LIMIT sqlc.arg('limit_value') OFFSET sqlc.arg('offset_value');

-- name: FindUserBookByISBN13 :one
SELECT
sqlc.embed(ub), -- noqa: AL03
sqlc.embed(b) -- noqa: AL03
FROM books.user_books AS ub
INNER JOIN books.books AS b ON ub.book_id = b.id
WHERE ub.user_id = sqlc.arg('user_id') AND b.isbn13 = sqlc.arg('isbn13')
LIMIT 1; -- noqa: AM09

-- name: FindUserBookByTitleAndAuthor :one
SELECT
sqlc.embed(ub), -- noqa: AL03
sqlc.embed(b) -- noqa: AL03
FROM books.user_books AS ub
INNER JOIN books.books AS b ON ub.book_id = b.id
WHERE ub.user_id = sqlc.arg('user_id')
  AND LOWER(b.title) = LOWER(sqlc.arg('title'))
  AND EXISTS (
      SELECT 1 FROM UNNEST(b.authors) AS a
      WHERE LOWER(a) = LOWER(sqlc.arg('author'))
  )
LIMIT 1; -- noqa: AM09

-- name: DeleteUserBook :exec
DELETE FROM books.user_books
WHERE user_id = sqlc.arg('user_id') AND book_id = sqlc.arg('book_id');

-- name: UpdateTags :exec
UPDATE books.user_books
SET tags = sqlc.arg('tags'),
    kobo_sync_enabled_at = CASE
        WHEN sqlc.arg('kobo_sync')::boolean
            THEN COALESCE(kobo_sync_enabled_at, NOW())
    END,
    updated_at = NOW()
WHERE user_id = sqlc.arg('user_id') AND book_id = sqlc.arg('book_id');

-- name: UpdateFinishedAt :exec
UPDATE books.user_books
SET finished_at = sqlc.arg('finished_at'),
    updated_at = NOW()
WHERE user_id = sqlc.arg('user_id') AND book_id = sqlc.arg('book_id');

-- name: ListKoboSyncBooks :many
SELECT
b.id,
b.title,
b.authors,
bf.storage_key,
bf.size_bytes,
       bf.converter_version,
       ub.kobo_last_synced_converter_version,
       ub.kobo_last_synced_cover_image_id,
       COALESCE(ub.kobo_sync_enabled_at, ub.added_at) AS kobo_sync_enabled_at
FROM books.user_books AS ub
INNER JOIN books.books AS b ON ub.book_id = b.id
INNER JOIN books.book_files AS bf
    ON ub.book_id = bf.book_id
    AND ub.user_id = bf.user_id
    AND bf.status = 'ready'
    AND bf.format = 'kepub'
WHERE ub.user_id = sqlc.arg('user_id') AND 'kobo-sync' = ANY(ub.tags)
ORDER BY b.title;

-- name: UpdateKoboLastSynced :exec
UPDATE books.user_books
SET kobo_last_synced_converter_version = sqlc.arg('converter_version'),
    kobo_last_synced_cover_image_id = sqlc.arg('cover_image_id')
WHERE user_id = sqlc.arg('user_id') AND book_id = sqlc.arg('book_id');

-- name: UpsertKoboRemoval :exec
INSERT INTO books.kobo_removals (user_id, book_id)
VALUES (sqlc.arg('user_id'), sqlc.arg('book_id'))
ON CONFLICT (user_id, book_id) DO NOTHING;

-- name: DeleteKoboRemoval :exec
DELETE FROM books.kobo_removals
WHERE user_id = sqlc.arg('user_id') AND book_id = sqlc.arg('book_id');

-- name: ListKoboRemovals :many
SELECT
book_id,
removed_at
FROM books.kobo_removals
WHERE user_id = sqlc.arg('user_id');

-- name: ListBooksWithISBN13 :many
SELECT sqlc.embed(b)
FROM books.books AS b
WHERE b.isbn13 IS NOT NULL;

-- name: RefreshBookExternalData :exec
UPDATE books.books b
SET cover_url = NULLIF(sqlc.arg('cover_url'), ''),
    description = NULLIF(sqlc.arg('description'), ''),
    page_count = NULLIF(sqlc.arg('page_count'), 0),
    isbn13 = CASE
                WHEN sqlc.arg('isbn13')::text <> ''
                  AND NOT EXISTS (
                    SELECT 1 FROM books.books AS other
                    WHERE other.isbn13 = sqlc.arg('isbn13')
                      AND other.id <> sqlc.arg('book_id')
                  )
                THEN sqlc.arg('isbn13')
                ELSE b.isbn13
              END,
    title = sqlc.arg('title'),
    authors = sqlc.arg('authors'),
    metadata_source = NULLIF(sqlc.arg('metadata_source'), ''),
    updated_at = NOW()
WHERE b.id = sqlc.arg('book_id');

-- name: UpdateResyncScanStatus :exec
UPDATE books.books
SET unicat_found = COALESCE(sqlc.arg('unicat_found'), unicat_found),
    hardcover_found = COALESCE(sqlc.arg('hardcover_found'), hardcover_found),
    last_resync_at = NOW()
WHERE id = sqlc.arg('book_id');

-- name: ListCatalogBooks :many
SELECT sqlc.embed(b)
FROM books.books AS b
WHERE b.source_url IS NULL
ORDER BY (
    (b.unicat_found IS TRUE)::int
    + (b.hardcover_found IS TRUE)::int
), b.title;

-- name: ListBooksInExactSources :many
SELECT sqlc.embed(b)
FROM books.books AS b
WHERE (b.unicat_found IS TRUE) = sqlc.arg('unicat')::boolean
  AND (b.hardcover_found IS TRUE) = sqlc.arg('hardcover')::boolean
ORDER BY b.title;

-- name: GetCatalogWithUserOverlay :many
SELECT
    b.id AS book_id,
    ub.tags AS user_book_tags,
    ub.shelf_positions AS user_book_shelf_positions,
    ub.rating AS user_book_rating,
    ub.finished_at AS user_book_finished_at,
    ub.physical_page_count AS user_book_physical_page_count,
    b.id AS book_row_id,
    b.title,
    b.authors,
    b.isbn13,
    b.cover_url,
    b.description,
    b.page_count,
    b.source_url,
    b.created_at,
    b.updated_at,
    b.series_name,
    b.series_position,
    b.series_position_end,
    b.series_total,
    COALESCE(ub.id, '00000000-0000-0000-0000-000000000000'::uuid)
        AS user_book_id,
    COALESCE(ub.user_id, '') AS user_book_user_id,
    COALESCE(ub.status, '') AS user_book_status,
    COALESCE(ub.progress_mode, '') AS user_book_progress_mode,
    COALESCE(ub.current_page, 0) AS user_book_current_page,
    COALESCE(ub.progress_percent, 0) AS user_book_progress_percent,
    COALESCE(ub.added_at, b.created_at) AS user_book_added_at,
    COALESCE(ub.updated_at, b.updated_at) AS user_book_updated_at,
    b.content_html IS NOT NULL AND b.content_html <> '' AS has_content
FROM books.books AS b
LEFT JOIN books.user_books AS ub
    ON b.id = ub.book_id AND ub.user_id = sqlc.arg('user_id')
WHERE b.source_url IS NULL
ORDER BY b.title;

-- name: ListUserBookOwners :many
SELECT DISTINCT user_id
FROM books.user_books
WHERE book_id = ANY(sqlc.arg('book_ids')::text[]::uuid[]);

-- name: GetBooksByIDs :many
SELECT sqlc.embed(b)
FROM books.books AS b
WHERE b.id = ANY(sqlc.arg('book_ids')::text[]::uuid[]);

-- name: ListShelves :many
SELECT name FROM books.shelves
WHERE user_id = sqlc.arg('user_id');

-- name: EnsureShelf :exec
INSERT INTO books.shelves (user_id, name)
VALUES (sqlc.arg('user_id'), sqlc.arg('name'))
ON CONFLICT DO NOTHING;

-- name: MoveShelfBooks :execrows
UPDATE books.user_books
SET status = sqlc.arg('new_name'), updated_at = NOW()
WHERE user_id = sqlc.arg('user_id') AND status = sqlc.arg('old_name');

-- name: RenameShelfRegistry :exec
WITH removed AS (
    DELETE FROM books.shelves s
    WHERE s.user_id = sqlc.arg('user_id') AND s.name = sqlc.arg('old_name')
)

INSERT INTO books.shelves (user_id, name)
VALUES (sqlc.arg('user_id'), sqlc.arg('new_name'))
ON CONFLICT DO NOTHING;

-- name: DeleteShelfRegistry :exec
DELETE FROM books.shelves
WHERE user_id = sqlc.arg('user_id') AND name = sqlc.arg('name');

-- name: RenameTag :execrows
UPDATE books.user_books
SET tags = ARRAY_REPLACE(
        tags, sqlc.arg('old_name')::text, sqlc.arg('new_name')::text
    ),
    updated_at = NOW()
WHERE user_id = sqlc.arg('user_id')
  AND sqlc.arg('old_name')::text = ANY(tags);

-- name: DeleteTag :execrows
UPDATE books.user_books
SET tags = ARRAY_REMOVE(tags, sqlc.arg('name')::text), updated_at = NOW()
WHERE user_id = sqlc.arg('user_id')
  AND sqlc.arg('name')::text = ANY(tags);

-- name: GetKoboSyncBook :one
SELECT
b.id,
b.title,
b.authors,
bf.storage_key,
bf.size_bytes,
       bf.converter_version,
ub.kobo_last_synced_converter_version,
       ub.kobo_last_synced_cover_image_id
FROM books.user_books AS ub
INNER JOIN books.books AS b ON ub.book_id = b.id
INNER JOIN books.book_files AS bf
    ON ub.book_id = bf.book_id
    AND ub.user_id = bf.user_id
    AND bf.status = 'ready'
    AND bf.format = 'kepub'
WHERE ub.user_id = sqlc.arg('user_id')
  AND ub.book_id = sqlc.arg('book_id')
  AND 'kobo-sync' = ANY(ub.tags);

-- name: UpsertBookBySourceURL :one
INSERT INTO books.books
    (title, authors, cover_url, description, page_count, source_url)
VALUES (
    sqlc.arg('title'),
    COALESCE(sqlc.arg('authors'), '{}'::text[]),
    sqlc.arg('cover_url'),
    sqlc.arg('description'),
    sqlc.arg('page_count'),
    sqlc.arg('source_url')
)
ON CONFLICT (source_url) WHERE source_url IS NOT NULL
DO UPDATE SET
    title = excluded.title,
    authors = excluded.authors,
    cover_url = COALESCE(excluded.cover_url, books.books.cover_url),
    description = COALESCE(
        excluded.description, books.books.description
    ),
    page_count = COALESCE(excluded.page_count, books.books.page_count),
    updated_at = NOW()
RETURNING *;

-- name: GetBookBySourceURL :one
SELECT sqlc.embed(b)
FROM books.books AS b
WHERE b.source_url = sqlc.arg('source_url');

-- name: SetBookContentHTML :exec
UPDATE books.books SET content_html = sqlc.arg('content_html')
WHERE id = sqlc.arg('book_id');

-- name: GetBookContentHTML :one
SELECT b.content_html
FROM books.user_books AS ub
INNER JOIN books.books AS b ON ub.book_id = b.id
WHERE ub.user_id = sqlc.arg('user_id') AND ub.book_id = sqlc.arg('book_id');

-- name: GetPhysicalCopy :one
SELECT
    ub.physical_anchors,
    COALESCE(ub.physical_page_count, b.page_count, 0) AS physical_page_count,
    COALESCE(ub.physical_text_start_page, 1) AS physical_text_start_page,
    sqlc.arg('tag')::text = ANY(ub.tags) AS syncable
FROM books.user_books AS ub
INNER JOIN books.books AS b ON ub.book_id = b.id
WHERE ub.user_id = sqlc.arg('user_id') AND ub.book_id = sqlc.arg('book_id');

-- name: UpdatePhysicalCopy :execrows
UPDATE books.user_books
SET physical_page_count = NULLIF(sqlc.arg('page_count'), 0),
    physical_text_start_page = NULLIF(sqlc.arg('text_start_page'), 0),
    physical_anchors = sqlc.arg('anchors'),
    updated_at = NOW()
WHERE user_id = sqlc.arg('user_id') AND book_id = sqlc.arg('book_id');

-- name: SetCurrentPageIfLatest :exec
UPDATE books.user_books ub
SET current_page = sqlc.arg('page'), updated_at = NOW()
WHERE ub.user_id = sqlc.arg('user_id') AND ub.book_id = sqlc.arg('book_id')
  AND EXISTS (
      SELECT 1 FROM books.book_reading_state AS rs
      WHERE rs.user_id = sqlc.arg('user_id')
        AND rs.book_id = sqlc.arg('book_id')
        AND rs.source <> sqlc.arg('physical_source')::text
        AND rs.updated_at = sqlc.arg('state_updated_at')
  );

-- name: UpdateLibraryProgress :exec
UPDATE books.user_books
SET progress_percent = sqlc.arg('percent'),
    progress_mode = sqlc.arg('mode'),
    status = CASE
        WHEN status IN (
            sqlc.arg('status_to_read')::text,
            sqlc.arg('status_dropped')::text
        )
        THEN sqlc.arg('status_reading')::text
        ELSE status
    END,
    updated_at = NOW()
WHERE user_id = sqlc.arg('user_id') AND book_id = sqlc.arg('book_id');

-- name: UpdateProgress :exec
UPDATE books.user_books
SET progress_mode = sqlc.arg('mode'),
    current_page = sqlc.arg('current_page'),
    progress_percent = sqlc.arg('progress_percent'),
    updated_at = NOW()
WHERE user_id = sqlc.arg('user_id') AND book_id = sqlc.arg('book_id');
