-- Public dashboard share links are gone: the dashboard app no longer exists,
-- so nothing resolves these tokens and no code reads the table.

-- +goose Up
-- +goose StatementBegin
DROP TABLE IF EXISTS global.profile_shares;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS global.profile_shares (
    user_id TEXT NOT NULL,
    app TEXT NOT NULL CHECK (app IN ('reading', 'games')),
    token TEXT UNIQUE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, app)
);
-- +goose StatementEnd
