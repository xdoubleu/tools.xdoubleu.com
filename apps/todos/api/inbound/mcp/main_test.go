package mcp_test

import (
	"os"
	"testing"

	todos "tools.xdoubleu.com/apps/todos/api"
	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
	"tools.xdoubleu.com/internal/kit/database/postgres"
)

//nolint:gochecknoglobals //needed for tests
var testApp *todos.Todos

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

const userID = todostest.UserID

func TestMain(m *testing.M) {
	testApp, testDB = todostest.New()
	os.Exit(m.Run())
}
