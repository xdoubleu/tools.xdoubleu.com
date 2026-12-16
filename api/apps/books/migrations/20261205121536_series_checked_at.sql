-- +goose Up
-- +goose StatementBegin
-- New nullable column, no backfill: NULL means the series backfill job has not
-- looked this book up on Hardcover yet.
ALTER TABLE books.books ADD COLUMN series_checked_at TIMESTAMPTZ;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE books.books DROP COLUMN series_checked_at;
-- +goose StatementEnd
