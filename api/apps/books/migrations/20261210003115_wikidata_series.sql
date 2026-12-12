-- +goose Up
-- +goose StatementBegin
-- New nullable columns, no backfill: the series a Wikidata lookup found for the
-- book, kept beside Hardcover's series_name; NULL wikidata_checked_at means
-- not looked up yet.
ALTER TABLE books.books
ADD COLUMN wikidata_series_name TEXT,
ADD COLUMN wikidata_series_position DOUBLE PRECISION,
ADD COLUMN wikidata_checked_at TIMESTAMPTZ;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE books.books
DROP COLUMN wikidata_series_name,
DROP COLUMN wikidata_series_position,
DROP COLUMN wikidata_checked_at;
-- +goose StatementEnd
