-- +goose Up
-- +goose StatementBegin
-- New nullable column, no backfill: NULL means the book covers one volume.
ALTER TABLE books.books ADD COLUMN series_position_end DOUBLE PRECISION;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE books.books DROP COLUMN series_position_end;
-- +goose StatementEnd
