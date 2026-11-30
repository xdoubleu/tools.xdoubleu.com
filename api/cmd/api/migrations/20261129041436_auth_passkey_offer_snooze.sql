-- Per-user state of the "add a passkey" offer shown after password sign-in:
-- how often the person said "Not now", and until when the offer is snoozed.

-- +goose Up
-- +goose StatementBegin
ALTER TABLE auth.users
ADD COLUMN IF NOT EXISTS passkey_offer_dismissals INTEGER NOT NULL DEFAULT 0,
ADD COLUMN IF NOT EXISTS passkey_offer_snoozed_until TIMESTAMPTZ;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE auth.users
DROP COLUMN IF EXISTS passkey_offer_snoozed_until,
DROP COLUMN IF EXISTS passkey_offer_dismissals;
-- +goose StatementEnd
