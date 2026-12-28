-- +goose Up
-- +goose StatementBegin
CREATE SCHEMA IF NOT EXISTS connections;

CREATE TABLE IF NOT EXISTS connections.accounts (
    site TEXT NOT NULL,
    -- The Pocket ID user ID. Empty for an account of the whole platform.
    person_id TEXT,
    -- Both sealed with this app's own key, which isn't in the database.
    access_token BYTEA NOT NULL,
    refresh_token BYTEA,
    expires_at TIMESTAMPTZ,
    -- What was asked for when signing in, to see when an app needs more.
    scopes TEXT NOT NULL,
    connected_by TEXT NOT NULL,
    connected_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE NULLS NOT DISTINCT (site, person_id),
    -- A person's account can never pass for the platform's, or the reverse.
    CHECK ((site IN ('github', 'sentry')) = (person_id IS NULL))
);
-- +goose StatementEnd
