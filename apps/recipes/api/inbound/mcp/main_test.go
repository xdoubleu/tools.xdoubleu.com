package mcp_test

import (
	"net/http"
	"os"
	"testing"

	recipes "tools.xdoubleu.com/apps/recipes/api"
	"tools.xdoubleu.com/apps/recipes/api/internal/recipestest"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/testhelper"
)

//nolint:gochecknoglobals //needed for tests
var testApp *recipes.Recipes

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

const userID = recipestest.UserID

func TestMain(m *testing.M) {
	testApp, testDB = recipestest.New()
	os.Exit(m.Run())
}

func getRoutes() http.Handler {
	return testhelper.BuildMux(testApp)
}
