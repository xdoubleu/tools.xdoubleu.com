package rpc_test

import (
	"net/http"
	"os"
	"testing"

	polls "tools.xdoubleu.com/apps/polls/api"
	"tools.xdoubleu.com/apps/polls/api/internal/pollstest"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/kit/testhelper"
)

//nolint:gochecknoglobals //needed for tests
var testApp *polls.Polls

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

const userID = pollstest.UserID

func TestMain(m *testing.M) {
	testApp, testDB = pollstest.New()
	os.Exit(m.Run())
}

func getRoutes() http.Handler {
	return testhelper.BuildMux(testApp)
}
