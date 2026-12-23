-- Emailed one-time links that verify an address and start a restricted session
-- able only to register the first passkey, which creates the account. Only the
-- link's hash is stored. user_id is the id the account will get; no auth.users
-- row exists until the sign-up completes.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS auth.signup_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL,
    user_id UUID NOT NULL DEFAULT gen_random_uuid(),
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    -- The link was opened.
    used_at TIMESTAMPTZ,
    -- The passkey was registered and the account created.
    completed_at TIMESTAMPTZ,
    -- The pending passkey registration, single-use.
    challenge JSONB,
    challenge_expires_at TIMESTAMPTZ
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS auth.signup_tokens;
-- +goose StatementEnd
