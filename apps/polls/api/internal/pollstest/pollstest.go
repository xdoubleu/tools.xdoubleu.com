// Package pollstest sets up the polls app on the test database.
package pollstest

import (
	"context"

	polls "tools.xdoubleu.com/apps/polls/api"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/kit/logging"
	"tools.xdoubleu.com/internal/kit/testhelper"
	sharedmocks "tools.xdoubleu.com/internal/mocks"
)

// UserID is the signed-in user of the mocked auth service.
const UserID = "4001e9cf-3fbe-4b09-863f-bd1654cfbf76"

// New returns the app on a freshly migrated polls schema, and its database.
func New() (*polls.Polls, postgres.DB) {
	cfg := testhelper.NewTestConfig()
	db := testhelper.ConnectTestDB(cfg.DBDsn)
	app := polls.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(UserID),
		logging.NewNopLogger(),
		cfg,
		db,
	)

	if _, err := db.Exec(
		context.Background(),
		"DROP SCHEMA IF EXISTS polls CASCADE",
	); err != nil {
		panic(err)
	}
	if err := app.ApplyMigrations(context.Background(), db); err != nil {
		panic(err)
	}
	return app, db
}
