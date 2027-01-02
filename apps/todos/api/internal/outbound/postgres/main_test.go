package postgres_test

import (
	"os"
	"testing"

	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
	dbpostgres "tools.xdoubleu.com/common/api/kit/database/postgres"
)

//nolint:gochecknoglobals //needed for tests
var testDB dbpostgres.DB

func TestMain(m *testing.M) {
	_, testDB = todostest.New()
	os.Exit(m.Run())
}
