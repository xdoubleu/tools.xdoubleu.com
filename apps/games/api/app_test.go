package games_test

import (
	"context"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	games "tools.xdoubleu.com/apps/games/api"
	"tools.xdoubleu.com/apps/games/api/internal/gamestest"
	gamesv1connect "tools.xdoubleu.com/gen/games/v1/gamesv1connect"
	"tools.xdoubleu.com/internal/config"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/kit/logging"
	"tools.xdoubleu.com/internal/kit/testhelper"
	sharedmocks "tools.xdoubleu.com/internal/mocks"
)

var testApp *games.Games //nolint:gochecknoglobals //needed for tests

//nolint:gochecknoglobals //needed for tests
var (
	userID      = gamestest.UserID
	testCfg     config.Config
	testDB      postgres.DB
	accessToken = gamestest.AccessToken()
)

func TestMain(m *testing.M) {
	f := gamestest.Setup()
	testApp, testCfg, testDB = f.App, f.Cfg, f.DB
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

func newGamesTestClient(t *testing.T) gamesv1connect.GamesServiceClient {
	t.Helper()
	return gamestest.NewClient(t, getRoutes())
}
