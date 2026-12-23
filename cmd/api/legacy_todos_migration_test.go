package main

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/kit/logging"
)

// TestApplyMigrations_LegacyTodosSchema: the schema the removed first todos app
// left behind is moved aside, so the current todos app migrates and stays enabled.
func TestApplyMigrations_LegacyTodosSchema(t *testing.T) {
	ctx := context.Background()
	name := "legacy_todos_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err := testApp.db.Exec(ctx, "CREATE DATABASE "+name)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testApp.db.Exec(
			context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)",
		)
	})

	dsn, err := url.Parse(testApp.config.DBDsn)
	require.NoError(t, err)
	dsn.Path = "/" + name
	db, err := newDBPool(logging.NewNopLogger(), dsn.String(), 4)
	require.NoError(t, err)
	t.Cleanup(db.Close)

	// The old app's shape: no project_id on tasks, plus its marker table.
	_, err = db.Exec(ctx, `
		CREATE SCHEMA todos;
		CREATE TABLE todos.workspaces (id UUID PRIMARY KEY);
		CREATE TABLE todos.tasks (id UUID PRIMARY KEY, owner_user_id TEXT NOT NULL);
		CREATE INDEX idx_tasks_owner ON todos.tasks (owner_user_id);
		INSERT INTO todos.workspaces VALUES (gen_random_uuid());
	`)
	require.NoError(t, err)

	app := NewApplication(ctx, logging.NewNopLogger(), testApp.config, db)
	require.NoError(t, app.ApplyMigrations(db))
	require.NotContains(t, app.disabledApps.Names(), "todos",
		fmt.Sprint(app.disabledApps))

	var legacyRows, projectIDCols int
	require.NoError(t, db.QueryRow(ctx,
		"SELECT count(*) FROM todos_legacy.workspaces").Scan(&legacyRows))
	require.Equal(t, 1, legacyRows)
	require.NoError(t, db.QueryRow(ctx, `
		SELECT count(*) FROM information_schema.columns
		WHERE table_schema = 'todos' AND table_name = 'tasks'
			AND column_name = 'project_id'`).Scan(&projectIDCols))
	require.Equal(t, 1, projectIDCols)
}
