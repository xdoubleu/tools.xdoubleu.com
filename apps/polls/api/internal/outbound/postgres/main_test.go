package postgres_test

import (
	"os"
	"testing"

	"tools.xdoubleu.com/apps/polls/api/internal/pollstest"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

func TestMain(m *testing.M) {
	_, testDB = pollstest.New()
	os.Exit(m.Run())
}
