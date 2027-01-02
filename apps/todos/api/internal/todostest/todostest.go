// Package todostest sets up the todos app on the test database.
package todostest

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	todos "tools.xdoubleu.com/apps/todos/api"
	"tools.xdoubleu.com/common/api/factoryboard"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/logging"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
	"tools.xdoubleu.com/common/api/testhelper"
)

// UserID is the signed-in user of the mocked auth service.
const UserID = "4001e9cf-3fbe-4b09-863f-bd1654cfbf76"

// New returns the app on a freshly migrated todos schema, and its database.
func New(options ...todos.Option) (*todos.Todos, postgres.DB) {
	cfg := testhelper.NewTestConfig()
	db := testhelper.ConnectTestDB(cfg.DBDsn)
	app := todos.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(UserID),
		logging.NewNopLogger(),
		cfg,
		db,
		options...,
	)

	if _, err := db.Exec(
		context.Background(),
		"DROP SCHEMA IF EXISTS todos CASCADE",
	); err != nil {
		panic(err)
	}
	if err := app.ApplyMigrations(context.Background(), db); err != nil {
		panic(err)
	}
	return app, db
}

// Clean removes the user's rows when the test ends.
func Clean(t *testing.T, db postgres.DB) {
	t.Helper()
	t.Cleanup(func() {
		for _, table := range []string{
			"comments", "sections", "tasks", "webhooks", "projects", "labels",
		} {
			_, err := db.Exec(
				context.Background(),
				"DELETE FROM todos."+table+" WHERE owner_user_id = $1", UserID,
			)
			require.NoError(t, err)
		}
		for _, table := range []string{"comments", "tasks", "labels"} {
			_, err := db.Exec(
				context.Background(),
				"DELETE FROM todos."+table+" WHERE owner_user_id = $1",
				factoryboard.Owner,
			)
			require.NoError(t, err)
		}
	})
}

// NewProject inserts an owned project for the test user and returns its id.
func NewProject(t *testing.T, db postgres.DB, name string) string {
	t.Helper()
	Clean(t, db)
	id := uuid.NewString()
	_, err := db.Exec(t.Context(), `
		INSERT INTO todos.projects (id, owner_user_id, name, color)
		VALUES ($1, $2, $3, '')`, id, UserID, name)
	require.NoError(t, err)
	return id
}

// Date is the day offsetDays from today, as the API writes it.
func Date(offsetDays int) string {
	return time.Now().UTC().AddDate(0, 0, offsetDays).Format(time.DateOnly)
}
