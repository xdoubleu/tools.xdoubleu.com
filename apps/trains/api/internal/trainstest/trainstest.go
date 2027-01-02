// Package trainstest sets up the trains app on the test database.
package trainstest

import (
	"context"
	"testing"

	trains "tools.xdoubleu.com/apps/trains/api"
	"tools.xdoubleu.com/apps/trains/api/internal/outbound/irail/irailtest"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/logging"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
	"tools.xdoubleu.com/common/api/testhelper"
)

// UserID is the signed-in user of the mocked auth service.
const UserID = "4001e9cf-3fbe-4b09-863f-bd1654cfbf76"

// Migrate applies the trains migrations and returns the test database.
func Migrate() postgres.DB {
	cfg := testhelper.NewTestConfig()
	pool := testhelper.ConnectTestDB(cfg.DBDsn)

	// Migrations don't touch the railway, so this app needs no client.
	migrator := trains.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(UserID),
		logging.NewNopLogger(), cfg, pool, nil,
	)
	if err := migrator.ApplyMigrations(context.Background(), pool); err != nil {
		panic(err)
	}
	return pool
}

// NewApp builds the app over the recorded iRail responses.
func NewApp(t *testing.T, db postgres.DB) *trains.Trains {
	t.Helper()
	return trains.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(UserID),
		logging.NewNopLogger(), testhelper.NewTestConfig(), db,
		irailtest.NewFixtureClient(t),
	)
}
