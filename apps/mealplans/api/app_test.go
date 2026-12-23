package mealplans_test

import (
	"context"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	mealplans "tools.xdoubleu.com/apps/mealplans/api"
	"tools.xdoubleu.com/apps/mealplans/api/internal/mealplanstest"
	recipes "tools.xdoubleu.com/apps/recipes/api"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/kit/logging"
	"tools.xdoubleu.com/internal/kit/testhelper"
	sharedmocks "tools.xdoubleu.com/internal/mocks"
	"tools.xdoubleu.com/internal/platform/family"
)

//nolint:gochecknoglobals //needed for tests
var testApp *mealplans.MealPlans

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

const userID = mealplanstest.UserID

func recipesApp() *recipes.Recipes {
	cfg := testhelper.NewTestConfig()
	db := testhelper.ConnectTestDB(cfg.DBDsn)
	return recipes.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(userID),
		logging.NewNopLogger(),
		cfg,
		db,
		family.NewFamilyRepository(db),
	)
}

func TestMain(m *testing.M) {
	testApp, testDB = mealplanstest.New(recipesApp())
	os.Exit(m.Run())
}

func getRoutes() http.Handler {
	return testhelper.BuildMux(testApp)
}

func TestGetDisplayName(t *testing.T) {
	assert.Equal(t, "Meal Plans", testApp.GetDisplayName())
}
