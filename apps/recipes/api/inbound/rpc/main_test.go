package rpc_test

import (
	"net/http"
	"os"
	"testing"

	recipes "tools.xdoubleu.com/apps/recipes/api"
	"tools.xdoubleu.com/apps/recipes/api/internal/recipestest"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/kit/testhelper"
	"tools.xdoubleu.com/internal/platform/family"
)

//nolint:gochecknoglobals //needed for tests
var testApp *recipes.Recipes

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

//nolint:gochecknoglobals //needed for tests
var familyRepo *family.Repository

const userID = recipestest.UserID

func TestMain(m *testing.M) {
	testApp, testDB = recipestest.New()
	familyRepo = family.NewFamilyRepository(testDB)
	os.Exit(m.Run())
}

func getRoutes() http.Handler {
	return testhelper.BuildMux(testApp)
}
