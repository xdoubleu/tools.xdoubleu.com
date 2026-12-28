-- +goose Up
-- +goose StatementBegin
-- The owner (user_id) decides who sees it, not the family it was made in.
-- family_id is no longer used.
ALTER TABLE recipes.recipes ALTER COLUMN family_id DROP NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
SELECT 1;
-- +goose StatementEnd
