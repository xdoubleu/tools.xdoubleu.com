package food_test

import (
	"os"
	"testing"

	food "tools.xdoubleu.com/apps/food/api"
	"tools.xdoubleu.com/apps/food/api/internal/mealplans/mealplanstest"
	"tools.xdoubleu.com/apps/food/api/internal/recipes/recipestest"
	"tools.xdoubleu.com/apps/food/api/internal/shoppinglist/shoppinglisttest"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/family"
)

//nolint:gochecknoglobals //needed for tests
var mealplansTestApp *food.MealPlans

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

//nolint:gochecknoglobals //needed for tests
var recipesTestApp *food.Recipes

//nolint:gochecknoglobals //needed for tests
var shoppinglistTestApp *food.ShoppingList

//nolint:gochecknoglobals //needed for tests
var familyRepo *family.Repository

func TestMain(m *testing.M) {
	mealplansTestApp, testDB = mealplanstest.New(recipesApp())
	recipesTestApp, _ = recipestest.New()
	shoppinglistTestApp, _ = shoppinglisttest.New(upstreamApps()...)
	familyRepo = family.NewFamilyRepository(testDB)
	os.Exit(m.Run())
}
