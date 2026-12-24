package mcp_test

import (
	"os"
	"testing"

	movies "tools.xdoubleu.com/apps/movies/api"
	"tools.xdoubleu.com/apps/movies/api/internal/movietest"
	"tools.xdoubleu.com/apps/movies/api/internal/services"
	"tools.xdoubleu.com/internal/config"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/kit/testhelper"
	"tools.xdoubleu.com/internal/platform/family"
)

//nolint:gochecknoglobals //needed for tests
var (
	testDB     postgres.DB
	testCfg    config.Config
	testFamily *family.Repository
)

func TestMain(m *testing.M) {
	testCfg = testhelper.NewTestConfig()
	testDB = movietest.Migrate()
	testFamily = family.NewFamilyRepository(testDB)
	os.Exit(m.Run())
}

func newApp(uid string, client services.Catalog) *movies.Movies {
	return movietest.NewApp(testDB, uid, client)
}
