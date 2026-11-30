-- The first todos app (removed by 00025) left its `todos` schema behind. The
-- current app's init skips those tables (CREATE ... IF NOT EXISTS), then fails
-- on their old columns, which disables the app at boot. Global migrations run
-- before app migrations, so move the old schema aside here, data and goose
-- table included; `todos.workspaces` exists only in the old app.

-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.tables
        WHERE table_schema = 'todos' AND table_name = 'workspaces'
    ) THEN
        ALTER SCHEMA todos RENAME TO todos_legacy;
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Not reversed: the current todos app owns the `todos` schema by then.
SELECT 1;
-- +goose StatementEnd
