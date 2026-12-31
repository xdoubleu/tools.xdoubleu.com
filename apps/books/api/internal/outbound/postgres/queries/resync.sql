-- name: DeleteAllResyncProposals :exec
DELETE FROM books.resync_proposals;

-- name: InsertResyncProposal :exec
INSERT INTO books.resync_proposals (book_id, proposals)
VALUES (sqlc.arg('book_id'), sqlc.arg('proposals')::jsonb);

-- name: ListResyncProposals :many
SELECT
    rp.proposals,
    sqlc.embed(b) -- noqa: AL03
FROM books.resync_proposals AS rp
INNER JOIN books.books AS b ON rp.book_id = b.id
ORDER BY b.title;

-- name: GetResyncProposal :one
SELECT
    rp.proposals,
    sqlc.embed(b) -- noqa: AL03
FROM books.resync_proposals AS rp
INNER JOIN books.books AS b ON rp.book_id = b.id
WHERE rp.book_id = sqlc.arg('book_id');

-- name: GetSourceStats :one
SELECT
    count(*) AS total_books,
    count(*) FILTER (WHERE unicat_found) AS unicat_found,
    count(*) FILTER (WHERE hardcover_found) AS hardcover_found,
    count(*) FILTER (WHERE unicat_found IS FALSE) AS unicat_missed,
    count(*) FILTER (WHERE hardcover_found IS FALSE) AS hardcover_missed,
    count(*) FILTER (WHERE unicat_found IS TRUE
        AND hardcover_found IS FALSE) AS unicat_unique,
    count(*) FILTER (WHERE hardcover_found IS TRUE
        AND unicat_found IS FALSE) AS hardcover_unique,
    count(*) FILTER (WHERE unicat_found IS TRUE
        AND hardcover_found IS TRUE) AS both_found,
    count(*) FILTER (WHERE unicat_found IS FALSE
        AND hardcover_found IS FALSE) AS both_missed,
    count(*) FILTER (WHERE last_resync_at IS NOT NULL
        AND NOT coalesce(unicat_found, FALSE)
        AND NOT coalesce(hardcover_found, FALSE)) AS not_found_anywhere,
    count(*) FILTER (WHERE last_resync_at IS NULL) AS never_scanned
FROM books.books
WHERE source_url IS NULL;

-- name: DeleteResyncProposal :exec
DELETE FROM books.resync_proposals
WHERE book_id = sqlc.arg('book_id');
