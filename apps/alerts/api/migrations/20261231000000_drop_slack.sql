-- +goose Up
-- +goose StatementBegin
DROP TABLE IF EXISTS alerts.settings;

UPDATE alerts.rules
SET destination = 'board'
WHERE destination <> 'board';

ALTER TABLE alerts.rules
DROP CONSTRAINT IF EXISTS rules_destination_check;

ALTER TABLE alerts.rules
ADD CONSTRAINT rules_destination_check CHECK (destination = 'board');
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE alerts.rules
DROP CONSTRAINT IF EXISTS rules_destination_check;

ALTER TABLE alerts.rules
ADD CONSTRAINT rules_destination_check CHECK (
    destination IN ('board', 'slack', 'both')
);

CREATE TABLE IF NOT EXISTS alerts.settings (
    id BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
    slack_webhook_sealed BYTEA,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- +goose StatementEnd
