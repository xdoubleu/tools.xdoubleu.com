// Package trainstest sets up the trains app on the test database.
package trainstest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/require"

	trains "tools.xdoubleu.com/apps/trains/api"
	"tools.xdoubleu.com/apps/trains/api/internal/outbound/irail/irailtest"
	"tools.xdoubleu.com/gen/trains/v1/trainsv1connect"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/testhelper"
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

// NewClient serves a new app's RPCs and returns a client for them.
func NewClient(t *testing.T, db postgres.DB) trainsv1connect.TrainServiceClient {
	t.Helper()
	ts := httptest.NewServer(gatetest.BuildMux(NewApp(t, db)))
	t.Cleanup(ts.Close)
	return trainsv1connect.NewTrainServiceClient(
		connect.NewClient(connecthttp.NewTransport(
			http.DefaultClient,
			ts.URL,
			connecthttp.WithReadMaxBytes(0),
			connecthttp.WithHTTPGet(),
		)),
	)
}

// Code returns err's RPC code.
func Code(t *testing.T, err error) connect.Code {
	t.Helper()
	require.Error(t, err)
	var connErr *connect.Error
	require.ErrorAs(t, err, &connErr)
	return connErr.Code()
}
