package http_test

import (
	"net/http"
	"os"
	"testing"

	todos "tools.xdoubleu.com/apps/todos/api"
	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
)

//nolint:gochecknoglobals //needed for tests
var testApp *todos.Todos

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

func TestMain(m *testing.M) {
	testApp, testDB = todostest.New()
	os.Exit(m.Run())
}

func getRoutes() http.Handler {
	return gatetest.BuildMux(todos.Standalone{Todos: testApp})
}
