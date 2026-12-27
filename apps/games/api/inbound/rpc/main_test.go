package rpc_test

import (
	"net/http"
	"os"
	"testing"

	games "tools.xdoubleu.com/apps/games/api"
	"tools.xdoubleu.com/apps/games/api/internal/gamestest"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
)

//nolint:gochecknoglobals //needed for tests
var (
	fixture     gamestest.Fixture
	testApp     *games.Games
	testDB      postgres.DB
	userID      = gamestest.UserID
	accessToken = gamestest.AccessToken()
)

func TestMain(m *testing.M) {
	fixture = gamestest.Setup()
	testApp, testDB = fixture.App, fixture.DB
	os.Exit(m.Run())
}

func getRoutes() http.Handler {
	return gatetest.BuildMux(testApp)
}

func seedSteamData(t *testing.T) {
	t.Helper()
	fixture.SeedSteamData(t)
}
