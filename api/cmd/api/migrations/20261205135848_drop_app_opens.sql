-- +goose Up
-- +goose StatementBegin
-- The per-app open counts only ranked the default phone tab bar pins, which
-- no longer follow usage. Nothing reads them, so no backfill.
DROP TABLE IF EXISTS global.app_opens;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS global.app_opens (
    user_id TEXT NOT NULL,
    day DATE NOT NULL,
    app TEXT NOT NULL,
    count INT NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, day, app)
);
-- +goose StatementEnd
