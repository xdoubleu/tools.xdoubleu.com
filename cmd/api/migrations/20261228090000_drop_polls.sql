-- Polls has its own database; these are the tables it left behind. Its polls
-- were copied first, and compared with the new ones.

-- +goose Up
-- +goose StatementBegin
DROP SCHEMA IF EXISTS polls CASCADE;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
SELECT 1;
-- +goose StatementEnd
