package polls_test

import (
	"context"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/polls"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/kit/logging"
	"tools.xdoubleu.com/internal/kit/testhelper"
	sharedmocks "tools.xdoubleu.com/internal/mocks"
)

//nolint:gochecknoglobals //needed for tests
var testApp *polls.Polls

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

//nolint:gochecknoglobals //needed for tests
var userID = "4001e9cf-3fbe-4b09-863f-bd1654cfbf76"

func TestMain(m *testing.M) {
	cfg := testhelper.NewTestConfig()

	postgresDB := testhelper.ConnectTestDB(cfg.DBDsn)
	testDB = postgresDB

	testApp = polls.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(userID),
		logging.NewNopLogger(),
		cfg,
		postgresDB,
	)

	if _, err := postgresDB.Exec(
		context.Background(),
		"DROP SCHEMA IF EXISTS polls CASCADE",
	); err != nil {
		panic(err)
	}
	if err := testApp.ApplyMigrations(context.Background(), postgresDB); err != nil {
		panic(err)
	}

	os.Exit(m.Run())
}

func getRoutes() http.Handler {
	return testhelper.BuildMux(testApp)
}

func TestNames(t *testing.T) {
	assert.Equal(t, "polls", testApp.GetName())
	assert.Equal(t, "Polls", testApp.GetDisplayName())
	assert.NoError(t, testApp.Start())
}
