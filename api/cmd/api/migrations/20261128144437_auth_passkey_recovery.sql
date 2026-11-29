-- Emailed one-time links that start a restricted session able only to register
-- a passkey. Only the link's hash is stored.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS auth.passkey_recovery_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES auth.users (id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    -- The link was opened.
    used_at TIMESTAMPTZ,
    -- The restricted session registered its passkey.
    completed_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS passkey_recovery_tokens_user_id_idx
ON auth.passkey_recovery_tokens (user_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS auth.passkey_recovery_tokens;
-- +goose StatementEnd
