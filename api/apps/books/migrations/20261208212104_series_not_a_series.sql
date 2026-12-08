-- +goose Up
-- +goose StatementBegin
-- New column defaulting to FALSE: existing entries keep their meaning.
ALTER TABLE books.series_entries
    ADD COLUMN not_a_series BOOLEAN NOT NULL DEFAULT FALSE;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE books.series_entries DROP COLUMN not_a_series;
-- +goose StatementEnd
