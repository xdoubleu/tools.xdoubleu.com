package http_test

import (
	"net/http"
	"os"
	"testing"

	polls "tools.xdoubleu.com/apps/polls/api"
	"tools.xdoubleu.com/apps/polls/api/internal/pollstest"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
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
	return gatetest.BuildMux(testApp)
}
