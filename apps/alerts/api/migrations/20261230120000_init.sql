-- +goose Up
-- +goose StatementBegin
CREATE SCHEMA IF NOT EXISTS alerts;
CREATE TABLE alerts.todos_hooks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    url TEXT NOT NULL,
    token_sealed BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE alerts.rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT true,
    match_source TEXT NOT NULL DEFAULT '',
    match_rule TEXT NOT NULL DEFAULT '',
    match_severity TEXT NOT NULL DEFAULT '',
    destination TEXT NOT NULL DEFAULT 'board' CHECK (destination IN ('board', 'slack', 'both')),
    todos_hook_id UUID REFERENCES alerts.todos_hooks (id) ON DELETE SET NULL,
    section TEXT NOT NULL DEFAULT '',
    labels TEXT[] NOT NULL DEFAULT '{}',
    priority INT NOT NULL DEFAULT 0 CHECK (priority BETWEEN 0 AND 4),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE alerts.deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    source TEXT NOT NULL,
    rule TEXT NOT NULL,
    fingerprint TEXT NOT NULL DEFAULT '',
    severity TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    source_url TEXT NOT NULL DEFAULT '',
    labels JSONB NOT NULL DEFAULT '{}',
    destination TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL CHECK (status IN ('sent', 'failed', 'ignored')),
    error TEXT NOT NULL DEFAULT '',
    result TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_deliveries_received ON alerts.deliveries (received_at DESC, id DESC);
CREATE TABLE alerts.settings (
    id BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
    slack_webhook_sealed BYTEA,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP SCHEMA IF EXISTS alerts CASCADE;
-- +goose StatementEnd
