// Package gamestest holds what the app's test packages share.
package gamestest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/require"

	games "tools.xdoubleu.com/apps/games/api"
	gamesdb "tools.xdoubleu.com/apps/games/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/games/api/internal/outbound/steam/steamtest"
	"tools.xdoubleu.com/apps/games/api/internal/services"
	gamesv1connect "tools.xdoubleu.com/gen/games/v1/gamesv1connect"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/config"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/testhelper"
)

// UserID is the signed-in user of the shared app.
const UserID = "4001e9cf-3fbe-4b09-863f-bd1654cfbf76"

// Fixture is a migrated app over the test database.
type Fixture struct {
	App *games.Games
	Cfg config.Config
	DB  postgres.DB
}

// AccessToken signs a request in as UserID.
func AccessToken() http.Cookie {
	//nolint:gosec //a test cookie: only name and value are sent
	return http.Cookie{Name: "accessToken", Value: "access"}
}

func newSteamClient(_ string) services.SteamClient {
	return steamtest.NewMockSteamClient()
}

// Setup migrates the schema and onboards UserID; it panics on failure, as
// TestMain has no test to fail.
func Setup() Fixture {
	ctx := context.Background()
	cfg := testhelper.NewTestConfig()
	cfg.SteamAPIKey = "test-steam-api-key"
	db := testhelper.ConnectTestDB(cfg.DBDsn)

	app := games.NewInner(
		ctx,
		sharedmocks.NewMockedAuthService(UserID),
		logging.NewNopLogger(),
		cfg,
		db,
		newSteamClient,
	)
	if err := app.ApplyMigrations(ctx, db); err != nil {
		panic(err)
	}
	//nolint:exhaustruct //intentionally empty to mark user as onboarded
	if err := app.SaveIntegrations(ctx, UserID, games.Integrations{}); err != nil {
		panic(err)
	}
	return Fixture{App: app, Cfg: cfg, DB: db}
}

// Services is the service layer over the fixture's database and the mock
// Steam client.
func (f Fixture) Services() *services.Services {
	ctx := context.Background()
	repos := gamesdb.New(f.DB)
	return services.New(
		ctx,
		logging.NewNopLogger(),
		f.Cfg,
		nil,
		services.Stores{
			Steam:        repos.Steam,
			Progress:     repos.Progress,
			Integrations: repos.Integrations,
			Series:       repos.Steam,
			Wikidata:     repos.Wikidata,
		},
		newSteamClient,
		sharedmocks.NewMockedAuthService(UserID),
	)
}

// SeedSteamData imports the mock client's games for UserID.
func (f Fixture) SeedSteamData(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, f.App.SaveIntegrations(
		ctx, UserID, games.Integrations{SteamUserID: "76561197960287930"},
	))
	require.NoError(t, f.Services().Steam.SyncUser(ctx, UserID))
}

// NewClient serves routes and returns an RPC client for them.
func NewClient(
	t *testing.T,
	routes http.Handler,
) gamesv1connect.GamesServiceClient {
	t.Helper()
	ts := httptest.NewServer(routes)
	t.Cleanup(ts.Close)
	return gamesv1connect.NewGamesServiceClient(
		connect.NewClient(connecthttp.NewTransport(
			http.DefaultClient,
			ts.URL,
			connecthttp.WithReadMaxBytes(0),
			connecthttp.WithHTTPGet(),
		)),
	)
}
