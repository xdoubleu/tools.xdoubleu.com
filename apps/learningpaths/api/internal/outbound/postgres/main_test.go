package postgres_test

import (
	"os"
	"testing"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/learningpathstest"
	"tools.xdoubleu.com/internal/config"
	"tools.xdoubleu.com/internal/kit/database/postgres"
)

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

//nolint:gochecknoglobals //needed for tests
var testCfg config.Config

const userID = learningpathstest.UserID

func TestMain(m *testing.M) {
	testCfg = learningpathstest.Config()
	_, testDB = learningpathstest.New(nil, nil)
	os.Exit(m.Run())
}
