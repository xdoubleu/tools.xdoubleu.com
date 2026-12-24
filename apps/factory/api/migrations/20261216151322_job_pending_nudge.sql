-- +goose Up
ALTER TABLE factory.jobs
    ADD COLUMN pending_nudge text NOT NULL DEFAULT '',
    ADD COLUMN nudge_sig text;

-- +goose Down
ALTER TABLE factory.jobs
    DROP COLUMN nudge_sig,
    DROP COLUMN pending_nudge;
