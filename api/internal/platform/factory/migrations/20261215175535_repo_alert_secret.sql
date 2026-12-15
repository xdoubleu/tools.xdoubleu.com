-- +goose Up
-- +goose StatementBegin
-- SHA-256 of the repo's alert webhook secret; empty means none was generated,
-- so the repo's alert URL answers 401. Nothing to backfill.
ALTER TABLE factory.repos ADD COLUMN alert_secret_hash text NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE factory.repos DROP COLUMN IF EXISTS alert_secret_hash;
-- +goose StatementEnd
