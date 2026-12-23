package rpc_test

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

func TestMain(m *testing.M) {
	testApp, testDB = todostest.New()
	os.Exit(m.Run())
}

const otherUserID = "9b2c1a52-0f0e-4d57-8a2e-2f4a6f3c1d10"
