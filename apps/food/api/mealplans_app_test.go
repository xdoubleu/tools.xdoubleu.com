package food_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	food "tools.xdoubleu.com/apps/food/api"
	"tools.xdoubleu.com/apps/food/api/internal/mealplans/mealplanstest"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/family"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/testhelper"
)

const userID = mealplanstest.UserID

func recipesApp() *food.Recipes {
	cfg := testhelper.NewTestConfig()
	db := testhelper.ConnectTestDB(cfg.DBDsn)
	return food.NewRecipes(
		context.Background(),
		sharedmocks.NewMockedAuthService(userID),
		logging.NewNopLogger(),
		cfg,
		db,
		family.NewFamilyRepository(db),
	)
}

func getRoutes() http.Handler {
	return testhelper.BuildMux(mealplansTestApp)
}

func TestGetDisplayName(t *testing.T) {
	assert.Equal(t, "Meal Plans", mealplansTestApp.GetDisplayName())
}
