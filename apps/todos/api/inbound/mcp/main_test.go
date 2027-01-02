package mcp_test

import (
	"os"
	"testing"

	todos "tools.xdoubleu.com/apps/todos/api"
	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

//nolint:gochecknoglobals //needed for tests
var testApp *todos.Todos

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

const (
	userID = todostest.UserID
	// oldUserID is the same person on the server that has the tools.
	oldUserID = "old-user"
)

func TestMain(m *testing.M) {
	testApp, testDB = todostest.New()
	os.Exit(m.Run())
}
