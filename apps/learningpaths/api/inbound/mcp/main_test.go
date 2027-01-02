package mcp_test

import (
	"os"
	"testing"

	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/learningpathstest"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

//nolint:gochecknoglobals //needed for tests
var testApp *learningpaths.LearningPaths

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

func TestMain(m *testing.M) {
	testApp, testDB = learningpathstest.New(nil, nil)
	os.Exit(m.Run())
}
