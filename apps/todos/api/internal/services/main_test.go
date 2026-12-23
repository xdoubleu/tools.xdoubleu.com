package services_test

import (
	"os"
	"testing"

	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
	"tools.xdoubleu.com/internal/kit/database/postgres"
)

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

const userID = todostest.UserID

func TestMain(m *testing.M) {
	_, testDB = todostest.New()
	os.Exit(m.Run())
}
