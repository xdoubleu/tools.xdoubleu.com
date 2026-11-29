-- A NULL password_hash is a passwordless (passkey-only) account. Existing rows
-- keep their hash; agent accounts keep their unusable '!' hash.

-- +goose Up
-- +goose StatementBegin
ALTER TABLE auth.users ALTER COLUMN password_hash DROP NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE auth.users SET password_hash = '!' WHERE password_hash IS NULL;
ALTER TABLE auth.users ALTER COLUMN password_hash SET NOT NULL;
-- +goose StatementEnd
