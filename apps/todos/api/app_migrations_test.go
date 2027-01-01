package todos_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func upSection(t *testing.T, file string) string {
	t.Helper()
	raw, err := os.ReadFile("migrations/" + file)
	require.NoError(t, err)
	up, _, found := strings.Cut(string(raw), "-- +goose Down")
	require.True(t, found)
	up = strings.ReplaceAll(up, "-- +goose Up", "")
	up = strings.ReplaceAll(up, "-- +goose StatementBegin", "")
	return strings.ReplaceAll(up, "-- +goose StatementEnd", "")
}

func downSection(t *testing.T, file string) string {
	t.Helper()
	raw, err := os.ReadFile("migrations/" + file)
	require.NoError(t, err)
	_, down, found := strings.Cut(string(raw), "-- +goose Down")
	require.True(t, found)
	down = strings.ReplaceAll(down, "-- +goose StatementBegin", "")
	return strings.ReplaceAll(down, "-- +goose StatementEnd", "")
}

// TestTaskNumbersMigrationBackfills builds tasks with the shape that predates
// the migration and checks their numbers follow created_at, id order.
func TestTaskNumbersMigrationBackfills(t *testing.T) {
	ctx := context.Background()
	pool, ok := testDB.(*pgxpool.Pool)
	require.True(t, ok)
	t.Cleanup(func() {
		_, err := testDB.Exec(ctx, "DROP SCHEMA IF EXISTS todos CASCADE")
		require.NoError(t, err)
		require.NoError(t, testApp.ApplyMigrations(ctx, pool))
	})

	_, err := testDB.Exec(ctx, "DROP SCHEMA IF EXISTS todos CASCADE")
	require.NoError(t, err)
	for _, file := range []string{
		"20261129184755_init.sql", "20261129195053_deadline_recur.sql",
	} {
		_, err = testDB.Exec(ctx, upSection(t, file))
		require.NoError(t, err)
	}
	for _, row := range []struct{ id, created string }{
		{"00000000-0000-0000-0000-000000000002", "2026-01-01T00:00:00Z"},
		{"00000000-0000-0000-0000-000000000001", "2026-01-01T00:00:00Z"},
		{"00000000-0000-0000-0000-000000000003", "2026-01-02T00:00:00Z"},
	} {
		_, err = testDB.Exec(ctx, `
			INSERT INTO todos.tasks (id, owner_user_id, title, created_at)
			VALUES ($1, 'u', $2, $3)`, row.id, "task "+row.id, row.created)
		require.NoError(t, err)
	}

	const board = "20261229000000_task_numbers_sections_comments.sql"
	_, err = testDB.Exec(ctx, upSection(t, board))
	require.NoError(t, err)

	rows, err := testDB.Query(ctx, `
		SELECT id::text, number FROM todos.tasks ORDER BY number`)
	require.NoError(t, err)
	defer rows.Close()
	type numbered struct {
		id     string
		number int64
	}
	var got []numbered
	for rows.Next() {
		var n numbered
		require.NoError(t, rows.Scan(&n.id, &n.number))
		got = append(got, n)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []numbered{
		{"00000000-0000-0000-0000-000000000001", 1},
		{"00000000-0000-0000-0000-000000000002", 2},
		{"00000000-0000-0000-0000-000000000003", 3},
	}, got)

	var next int64
	require.NoError(t, testDB.QueryRow(ctx, `
		INSERT INTO todos.tasks (owner_user_id, title)
		VALUES ('u', 'new') RETURNING number`).Scan(&next))
	assert.Equal(t, int64(4), next)
	_, err = testDB.Exec(ctx, `
		INSERT INTO todos.tasks (owner_user_id, title, number)
		VALUES ('u', 'duplicate', 1)`)
	assert.Error(t, err, "task numbers are unique")

	var projectID, sectionID, commentID string
	require.NoError(t, testDB.QueryRow(ctx, `
		INSERT INTO todos.projects (owner_user_id, name)
		VALUES ('u', 'Home') RETURNING id::text`).Scan(&projectID))
	require.NoError(t, testDB.QueryRow(ctx, `
		INSERT INTO todos.sections (owner_user_id, project_id, name)
		VALUES ('u', $1, 'Todo') RETURNING id::text`, projectID).Scan(&sectionID))
	require.NoError(t, testDB.QueryRow(ctx, `
		INSERT INTO todos.comments (owner_user_id, task_id, author, body)
		SELECT 'u', id, 'me', 'note' FROM todos.tasks WHERE id = $1
		RETURNING id::text`,
		"00000000-0000-0000-0000-000000000001").Scan(&commentID))
	assert.NotEmpty(t, commentID)

	_, err = testDB.Exec(ctx, downSection(t, board))
	require.NoError(t, err)
	var exists bool
	require.NoError(t, testDB.QueryRow(ctx,
		"SELECT to_regclass('todos.comments') IS NOT NULL").Scan(&exists))
	assert.False(t, exists)
	require.NoError(t, testDB.QueryRow(ctx,
		"SELECT count(*) > 0 FROM information_schema.columns "+
			"WHERE table_schema = 'todos' AND table_name = 'tasks' "+
			"AND column_name IN ('number', 'section_id')").Scan(&exists))
	assert.False(t, exists)
}

// TestWebhooksMigration checks the webhook table and task link up and down.
func TestWebhooksMigration(t *testing.T) {
	ctx := context.Background()
	pool, ok := testDB.(*pgxpool.Pool)
	require.True(t, ok)
	t.Cleanup(func() {
		_, err := testDB.Exec(ctx, "DROP SCHEMA IF EXISTS todos CASCADE")
		require.NoError(t, err)
		require.NoError(t, testApp.ApplyMigrations(ctx, pool))
	})

	_, err := testDB.Exec(ctx, "DROP SCHEMA IF EXISTS todos CASCADE")
	require.NoError(t, err)
	for _, file := range []string{
		"20261129184755_init.sql", "20261129195053_deadline_recur.sql",
		"20261229000000_task_numbers_sections_comments.sql",
	} {
		_, err = testDB.Exec(ctx, upSection(t, file))
		require.NoError(t, err)
	}
	const file = "20261230000000_webhooks.sql"
	_, err = testDB.Exec(ctx, upSection(t, file))
	require.NoError(t, err)

	var hasTokenHash bool
	require.NoError(t, testDB.QueryRow(ctx,
		"SELECT count(*) > 0 FROM information_schema.columns "+
			"WHERE table_schema = 'todos' AND table_name = 'webhooks' "+
			"AND column_name = 'token_hash'").Scan(&hasTokenHash))
	assert.False(t, hasTokenHash, "webhooks keep no token")

	var projectID, hookID, taskID string
	require.NoError(t, testDB.QueryRow(ctx, `
		INSERT INTO todos.projects (owner_user_id, name)
		VALUES ('u', 'Ops') RETURNING id::text`).Scan(&projectID))
	require.NoError(t, testDB.QueryRow(ctx, `
		INSERT INTO todos.webhooks (owner_user_id, project_id, name)
		VALUES ('u', $1, 'Alerts') RETURNING id::text`,
		projectID).Scan(&hookID))
	require.NoError(t, testDB.QueryRow(ctx, `
		INSERT INTO todos.tasks (
			owner_user_id, project_id, title, webhook_id, external_id
		) VALUES ('u', $1, 'from webhook', $2, 'alert-1')
		RETURNING id::text`, projectID, hookID).Scan(&taskID))

	_, err = testDB.Exec(ctx, `
		INSERT INTO todos.tasks (owner_user_id, title, webhook_id, external_id)
		VALUES ('u', 'duplicate', $1, 'alert-1')`, hookID)
	assert.Error(t, err, "webhook tasks with the same external id are unique")

	_, err = testDB.Exec(ctx, `
		INSERT INTO todos.tasks (owner_user_id, title, webhook_id, external_id)
		VALUES ('u', 'no external', $1, '')`, hookID)
	require.NoError(t, err)
	_, err = testDB.Exec(ctx, `
		INSERT INTO todos.tasks (owner_user_id, title, webhook_id, external_id)
		VALUES ('u', 'no external again', $1, '')`, hookID)
	require.NoError(t, err)

	_, err = testDB.Exec(ctx, "DELETE FROM todos.webhooks WHERE id = $1", hookID)
	require.NoError(t, err)
	var link *string
	require.NoError(t, testDB.QueryRow(ctx, `
		SELECT webhook_id::text FROM todos.tasks WHERE id = $1`, taskID).
		Scan(&link))
	assert.Nil(t, link)

	require.NoError(t, testDB.QueryRow(ctx, `
		INSERT INTO todos.webhooks (owner_user_id, project_id, name)
		VALUES ('u', $1, 'Cascade') RETURNING id::text`,
		projectID).Scan(&hookID))
	_, err = testDB.Exec(ctx, "DELETE FROM todos.projects WHERE id = $1", projectID)
	require.NoError(t, err)
	var hooks int
	require.NoError(t, testDB.QueryRow(ctx,
		"SELECT count(*) FROM todos.webhooks").Scan(&hooks))
	assert.Zero(t, hooks)

	_, err = testDB.Exec(ctx, downSection(t, file))
	require.NoError(t, err)
	var exists bool
	require.NoError(t, testDB.QueryRow(ctx,
		"SELECT to_regclass('todos.webhooks') IS NOT NULL").Scan(&exists))
	assert.False(t, exists)
	require.NoError(t, testDB.QueryRow(ctx,
		"SELECT count(*) > 0 FROM information_schema.columns "+
			"WHERE table_schema = 'todos' AND table_name = 'tasks' "+
			"AND column_name IN ('webhook_id', 'external_id')").Scan(&exists))
	assert.False(t, exists)
}

// TestFactoryBoardMigration checks the seeded system board and its hook row.
func TestFactoryBoardMigration(t *testing.T) {
	ctx := context.Background()
	pool, ok := testDB.(*pgxpool.Pool)
	require.True(t, ok)
	t.Cleanup(func() {
		_, err := testDB.Exec(ctx, "DROP SCHEMA IF EXISTS todos CASCADE")
		require.NoError(t, err)
		require.NoError(t, testApp.ApplyMigrations(ctx, pool))
	})

	_, err := testDB.Exec(ctx, "DROP SCHEMA IF EXISTS todos CASCADE")
	require.NoError(t, err)
	require.NoError(t, testApp.ApplyMigrations(ctx, pool))

	var projectName, owner string
	var locked bool
	require.NoError(t, testDB.QueryRow(ctx, `
		SELECT name, owner_user_id, locked FROM todos.projects
		WHERE id = 'f0000000-0000-4000-8000-000000000001'`).
		Scan(&projectName, &owner, &locked))
	assert.Equal(t, "Factory", projectName)
	assert.Equal(t, "system:factory", owner)
	assert.True(t, locked)

	rows, err := testDB.Query(ctx, `
		SELECT name FROM todos.sections
		WHERE owner_user_id = 'system:factory' ORDER BY position`)
	require.NoError(t, err)
	var names []string
	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))
		names = append(names, name)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []string{
		"Backlog", "Ready", "In progress", "In review", "Needs you",
		"Testing", "Done",
	}, names)

	var hookID, hookName string
	require.NoError(t, testDB.QueryRow(ctx, `
		SELECT id::text, name FROM todos.webhooks
		WHERE owner_user_id = 'system:factory'`).Scan(&hookID, &hookName))
	assert.Equal(t, "f0000000-0000-4000-8000-000000000201", hookID)
	assert.Equal(t, "Alerts", hookName)

	_, err = testDB.Exec(ctx, downSection(t,
		"20261231000000_factory_board.sql"))
	require.NoError(t, err)
	var rowsLeft int
	require.NoError(t, testDB.QueryRow(ctx, `
		SELECT count(*) FROM todos.projects WHERE owner_user_id = 'system:factory'`).
		Scan(&rowsLeft))
	assert.Zero(t, rowsLeft)
}

// TestFactoryBoardShareMigration checks the Factory project is shared with
// the Todos admin group and the share is removed on rollback.
func TestFactoryBoardShareMigration(t *testing.T) {
	ctx := context.Background()
	pool, ok := testDB.(*pgxpool.Pool)
	require.True(t, ok)
	t.Cleanup(func() {
		_, err := testDB.Exec(ctx, "DROP SCHEMA IF EXISTS todos CASCADE")
		require.NoError(t, err)
		require.NoError(t, testApp.ApplyMigrations(ctx, pool))
	})

	_, err := testDB.Exec(ctx, "DROP SCHEMA IF EXISTS todos CASCADE")
	require.NoError(t, err)
	require.NoError(t, testApp.ApplyMigrations(ctx, pool))

	var group string
	require.NoError(t, testDB.QueryRow(ctx, `
		SELECT group_name FROM todos.project_shares
		WHERE project_id = 'f0000000-0000-4000-8000-000000000001'`).
		Scan(&group))
	assert.Equal(t, "factory_admin", group)

	_, err = testDB.Exec(ctx, downSection(t,
		"20261231000001_factory_board_shares.sql"))
	require.NoError(t, err)
	var exists bool
	require.NoError(t, testDB.QueryRow(ctx,
		"SELECT to_regclass('todos.project_shares') IS NOT NULL").Scan(&exists))
	assert.False(t, exists)
}
