package rpc_test

import (
	"os"
	"testing"

	trains "tools.xdoubleu.com/apps/trains/api"
	"tools.xdoubleu.com/apps/trains/api/internal/trainstest"
	"tools.xdoubleu.com/gen/trains/v1/trainsv1connect"
	"tools.xdoubleu.com/internal/kit/database/postgres"
)

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

const userID = trainstest.UserID

func TestMain(m *testing.M) {
	testDB = trainstest.Migrate()
	os.Exit(m.Run())
}

func newApp(t *testing.T) *trains.Trains {
	t.Helper()
	return trainstest.NewApp(t, testDB)
}

func newTrainsTestClient(t *testing.T) trainsv1connect.TrainServiceClient {
	t.Helper()
	return trainstest.NewClient(t, testDB)
}
