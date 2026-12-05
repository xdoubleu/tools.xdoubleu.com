-- +goose Up
-- +goose StatementBegin
-- One triage verdict per backlog item. subject is the user for the personal
-- scope and the family's shared subject for the shared one. New table, so no
-- backfill.
CREATE TABLE IF NOT EXISTS taste.backlog_verdicts (
    subject TEXT NOT NULL,
    scope TEXT NOT NULL CHECK (scope IN ('personal', 'shared')),
    domain TEXT NOT NULL,
    app TEXT NOT NULL,
    item_id TEXT NOT NULL,
    verdict TEXT NOT NULL CHECK (verdict IN (
        'up_next', 'keep', 'consider_dropping'
    )),
    reason TEXT NOT NULL DEFAULT '',
    confidence INT NOT NULL DEFAULT 0,
    profile_hash TEXT NOT NULL DEFAULT '',
    -- Set by Keep: the item never returns as consider_dropping.
    dismissed BOOLEAN NOT NULL DEFAULT false,
    scored_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (subject, app, item_id)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS taste.backlog_verdicts;
-- +goose StatementEnd
