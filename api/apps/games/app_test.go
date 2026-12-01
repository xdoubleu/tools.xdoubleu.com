package games_test

import (
	"context"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/games"
	"tools.xdoubleu.com/apps/games/internal/mocks"
	"tools.xdoubleu.com/apps/games/pkg/steam"
	"tools.xdoubleu.com/internal/config"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/kit/logging"
	"tools.xdoubleu.com/internal/kit/testhelper"
	sharedmocks "tools.xdoubleu.com/internal/mocks"
)

var testApp *games.Games //nolint:gochecknoglobals //needed for tests

//nolint:gochecknoglobals //needed for tests
var userID = "4001e9cf-3fbe-4b09-863f-bd1654cfbf76"

//nolint:gochecknoglobals //needed for tests
var testCfg config.Config

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

//nolint:gochecknoglobals //needed for tests
var accessToken = http.Cookie{
	Name:  "accessToken",
	Value: "access",
}

func TestMain(m *testing.M) {
	var err error

	testCfg = testhelper.NewTestConfig()
	testCfg.SteamAPIKey = "test-steam-api-key"

	postgresDB := testhelper.ConnectTestDB(testCfg.DBDsn)
	testDB = postgresDB

	testApp = games.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(userID),
		logging.NewNopLogger(),
		testCfg,
		postgresDB,
		func(_ string) steam.Client {
			return mocks.NewMockSteamClient()
		},
	)

	err = testApp.ApplyMigrations(context.Background(), postgresDB)
	if err != nil {
		panic(err)
	}

	err = testApp.SaveIntegrations(
		context.Background(),
		userID,
		//nolint:exhaustruct //intentionally empty to mark user as onboarded
		games.Integrations{},
	)
	if err != nil {
		panic(err)
	}

	os.Exit(m.Run())
}

func getRoutes() http.Handler {
	return testhelper.BuildMux(testApp)
}

func TestGetDisplayName(t *testing.T) {
	assert.Equal(t, "Games", testApp.GetDisplayName())
}

// TestNew_ResolvesStoreItems covers the production constructor's hashed-asset
// resolver wiring; NewInner leaves it nil so tests stay hermetic.
func TestNew_ResolvesStoreItems(t *testing.T) {
	cfg := testhelper.NewTestConfig()
	cfg.SteamAPIKey = "test-key"
	app := games.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(userID),
		logging.NewNopLogger(),
		cfg,
		testDB,
	)
	assert.NotNil(t, app)
}
