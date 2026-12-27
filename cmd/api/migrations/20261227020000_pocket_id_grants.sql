-- +goose Up
-- +goose StatementBegin
-- What this app may ask Pocket ID about the person: their tokens, encrypted,
-- and when Pocket ID last answered.
ALTER TABLE auth.pocket_id_links
ADD COLUMN sealed_grant BYTEA,
ADD COLUMN confirmed_at TIMESTAMPTZ;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE auth.pocket_id_links
DROP COLUMN sealed_grant,
DROP COLUMN confirmed_at;
-- +goose StatementEnd
