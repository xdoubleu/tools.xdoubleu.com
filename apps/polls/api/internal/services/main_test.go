package services_test

import (
	"os"
	"testing"

	"tools.xdoubleu.com/apps/polls/api/internal/pollstest"
	"tools.xdoubleu.com/internal/kit/database/postgres"
)

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

func TestMain(m *testing.M) {
	_, testDB = pollstest.New()
	os.Exit(m.Run())
}
