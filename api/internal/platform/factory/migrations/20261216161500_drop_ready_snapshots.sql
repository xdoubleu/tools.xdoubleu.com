-- +goose Up
-- Auto pickup runs a Ready task's current text, so the snapshots taken at the
-- Ready move are no longer read.
ALTER TABLE factory.tasks
    DROP COLUMN ready_title,
    DROP COLUMN ready_body;

-- +goose Down
ALTER TABLE factory.tasks
    ADD COLUMN ready_title text,
    ADD COLUMN ready_body text;
