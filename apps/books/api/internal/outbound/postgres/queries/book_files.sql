-- name: DeleteBookFileByID :execrows
DELETE FROM books.book_files
WHERE id = sqlc.arg('file_id');

-- name: InsertBookFile :one
INSERT INTO books.book_files
    (book_id, user_id, format, storage_key, size_bytes,
     checksum, original_filename, status, source_file_id, converter_version)
VALUES (
    sqlc.arg('book_id'),
    sqlc.arg('user_id'),
    sqlc.arg('format'),
    sqlc.arg('storage_key'),
    sqlc.arg('size_bytes'),
    sqlc.arg('checksum'),
    sqlc.arg('original_filename'),
    sqlc.arg('status'),
    sqlc.arg('source_file_id'),
    sqlc.arg('converter_version')
)
RETURNING *;

-- name: GetBookFileByID :one
SELECT sqlc.embed(f)
FROM books.book_files AS f
WHERE f.id = sqlc.arg('file_id');

-- name: ListBookFilesByBook :many
SELECT sqlc.embed(f)
FROM books.book_files AS f
WHERE f.user_id = sqlc.arg('user_id') AND f.book_id = sqlc.arg('book_id')
ORDER BY f.created_at;

-- name: GetBookFileByBookAndFormat :one
SELECT sqlc.embed(f)
FROM books.book_files AS f
WHERE f.user_id = sqlc.arg('user_id')
  AND f.book_id = sqlc.arg('book_id')
  AND f.format = sqlc.arg('format')
ORDER BY f.created_at
LIMIT 1;

-- name: UpdateBookFileStatus :exec
UPDATE books.book_files
SET status = sqlc.arg('status'), updated_at = now()
WHERE id = sqlc.arg('file_id');

-- name: DeleteBookFile :exec
DELETE FROM books.book_files
WHERE id = sqlc.arg('file_id');

-- name: AllBookFileStorageKeys :many
SELECT DISTINCT storage_key FROM books.book_files;

-- name: CopyFigureStats :execrows
UPDATE books.book_files f
SET figure_count = a.figure_count, analysed_pages = a.analysed_pages
FROM books.book_files AS a
WHERE f.storage_key = a.storage_key
  AND f.analysed_pages IS NULL
  AND a.analysed_pages IS NOT NULL;

-- name: ListUnanalysed :many
SELECT
storage_key,
min(format)::text AS format
FROM books.book_files
WHERE status = sqlc.arg('status')
  AND format IN (sqlc.arg('format_pdf'), sqlc.arg('format_epub'))
GROUP BY storage_key
HAVING bool_and(analysed_pages IS NULL)
ORDER BY max(created_at) DESC
LIMIT sqlc.arg('limit_value');

-- name: SetFigureStats :exec
UPDATE books.book_files
SET figure_count = sqlc.arg('figure_count'),
    analysed_pages = sqlc.arg('analysed_pages')
WHERE storage_key = sqlc.arg('storage_key');

-- name: DeleteBookFilesByUserBook :execrows
DELETE FROM books.book_files
WHERE user_id = sqlc.arg('user_id') AND book_id = sqlc.arg('book_id');

-- name: UpdateBookFileAfterConversion :exec
UPDATE books.book_files
SET storage_key = sqlc.arg('storage_key'),
    size_bytes = sqlc.arg('size_bytes'),
    status = sqlc.arg('status'),
    converter_version = sqlc.arg('converter_version'),
    updated_at = now()
WHERE id = sqlc.arg('file_id');

-- name: FindBookFileByChecksumGlobal :one
SELECT sqlc.embed(f)
FROM books.book_files AS f
WHERE f.checksum = sqlc.arg('checksum')
LIMIT 1; -- noqa: AM09

-- name: FindBookFileByChecksumForUser :one
SELECT sqlc.embed(f)
FROM books.book_files AS f
WHERE f.user_id = sqlc.arg('user_id') AND f.checksum = sqlc.arg('checksum')
LIMIT 1; -- noqa: AM09

-- name: FindBookFileByStorageKeyGlobal :one
SELECT sqlc.embed(f)
FROM books.book_files AS f
WHERE f.storage_key = sqlc.arg('storage_key') AND f.status = 'ready'
LIMIT 1; -- noqa: AM09

-- name: CountBookFilesByStorageKey :one
SELECT count(*)
FROM books.book_files
WHERE storage_key = sqlc.arg('storage_key');

-- name: FindBookFileByChecksum :one
SELECT sqlc.embed(f)
FROM books.book_files AS f
WHERE f.user_id = sqlc.arg('user_id')
  AND f.book_id = sqlc.arg('book_id')
  AND f.format = sqlc.arg('format')
  AND f.checksum = sqlc.arg('checksum')
LIMIT 1; -- noqa: AM09

-- name: FindBookFilesByUser :many
SELECT DISTINCT ON (book_id, format)
    book_id,
    format,
    id,
    converter_version,
    figure_count,
    analysed_pages,
    status = 'ready' AS served_ready,
    bool_or(status = 'ready') OVER (PARTITION BY book_id, format)
        AS any_ready
FROM books.book_files
WHERE user_id = sqlc.arg('user_id')
ORDER BY book_id, format, created_at;

-- name: RepointAndDedupDelete :many
DELETE FROM books.book_files f
USING (
    SELECT
s.format,
s.checksum
    FROM books.book_files AS s
    WHERE s.user_id = sqlc.arg('user_id')
      AND s.book_id = sqlc.arg('to_book_id')
) winner
WHERE f.user_id = sqlc.arg('user_id')
  AND f.book_id = sqlc.arg('from_book_id')
  AND f.format = winner.format
  AND f.checksum = winner.checksum
RETURNING f.storage_key;

-- name: RepointBookFiles :exec
UPDATE books.book_files
SET book_id = sqlc.arg('to_book_id'), updated_at = now()
WHERE user_id = sqlc.arg('user_id') AND book_id = sqlc.arg('from_book_id');
