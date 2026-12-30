// Package todostest sets up the todos app on the test database.
package todostest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/require"

	todos "tools.xdoubleu.com/apps/todos/api"
	"tools.xdoubleu.com/gen/todos/v1/todosv1connect"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/factoryboard"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/testhelper"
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

// NewClient serves the app's RPCs and returns a client for them.
func NewClient(
	t *testing.T,
	app *todos.Todos,
	db postgres.DB,
) todosv1connect.TodosServiceClient {
	t.Helper()
	ts := httptest.NewServer(gatetest.BuildMux(app))
	t.Cleanup(ts.Close)
	Clean(t, db)
	return todosv1connect.NewTodosServiceClient(
		connect.NewClient(connecthttp.NewTransport(
			http.DefaultClient,
			ts.URL,
			connecthttp.WithReadMaxBytes(0),
		)),
	)
}

// Date is the day offsetDays from today, as the API writes it.
func Date(offsetDays int) string {
	return time.Now().UTC().AddDate(0, 0, offsetDays).Format(time.DateOnly)
}
