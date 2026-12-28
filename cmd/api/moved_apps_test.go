package main

import (
	"testing"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	todos "tools.xdoubleu.com/apps/todos/api"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/identity/pocketid"
	pocketidadapters "tools.xdoubleu.com/platform/api/identity/pocketid/adapters"
)

// TestTodosToolsUseTodosOwnDatabase: a task from a program lands where the new site
// shows it, under the person's Pocket ID account, and not in the old tables.
func TestTodosToolsUseTodosOwnDatabase(t *testing.T) {
	_, name := serviceDBNames(t)
	_, err := testApp.db.Exec(t.Context(), "CREATE DATABASE "+name)
	require.NoError(t, err)
	own := serviceDBPool(t, "", name)
	cfg := testApp.config
	cfg.TodosDBDsn = serviceDBURL(t, "", name)
	require.NoError(t, todos.New(t.Context(), nil, logging.NewNopLogger(), cfg, own).
		ApplyMigrations(t.Context(), own))

	server := NewApplication(t.Context(), logging.NewNopLogger(), cfg, testApp.db)
	before := testApp.apps
	testApp.apps = server.apps
	t.Cleanup(func() { testApp.apps = before })
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	session := appsMCPSession(t, accessToken.Value)
	add := func() bool {
		//nolint:exhaustruct // the defaults are fine
		res, callErr := session.CallTool(t.Context(), &mcp.CallToolParams{
			Name: "todos_add_task", Arguments: map[string]any{"title": "Buy milk"},
		})
		return callErr == nil && !res.IsError
	}
	assert.False(t, add(), "without a Pocket ID account there is nobody to add it for")

	links, subject := pocketidadapters.NewLinks(testApp.db), uuid.NewString()
	require.NoError(t, links.Link(t.Context(), testUserID,
		pocketid.Identity{Subject: subject, Username: "someone"}))
	t.Cleanup(func() { _ = links.Unlink(t.Context(), testUserID) })
	require.True(t, add())

	var owner string
	require.NoError(t, own.QueryRow(t.Context(),
		"SELECT owner_user_id FROM todos.tasks WHERE title = 'Buy milk'").Scan(&owner))
	assert.Equal(t, subject, owner)
	var old int
	require.NoError(t, testApp.db.QueryRow(t.Context(),
		"SELECT count(*) FROM todos.tasks WHERE owner_user_id IN ($1, $2)",
		testUserID, subject).Scan(&old))
	assert.Zero(t, old)
}
