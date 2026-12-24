-- +goose Up
-- +goose StatementBegin
-- A series the user wants, keyed by series name as in books.books.series_name.
-- New table, so no backfill.
CREATE TABLE books.series_entries (
    user_id TEXT NOT NULL,
    name TEXT NOT NULL,
    dropped BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, name)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE books.series_entries;
-- +goose StatementEnd
