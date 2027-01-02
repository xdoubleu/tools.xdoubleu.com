-- +goose Up
-- +goose StatementBegin
-- The category column was retired with the reading features; a database that
-- predates the split already dropped it, while a fresh one still has it from
-- 00009_reading_items.sql. Drop it everywhere so the schema matches the code.
ALTER TABLE books.books DROP CONSTRAINT IF EXISTS books_category_chk;
ALTER TABLE books.books DROP COLUMN IF EXISTS category;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE books.books ADD COLUMN category TEXT NOT NULL DEFAULT 'book';
ALTER TABLE books.books ADD CONSTRAINT books_category_chk
CHECK (category IN ('book', 'paper', 'article', 'rss'));
-- +goose StatementEnd
