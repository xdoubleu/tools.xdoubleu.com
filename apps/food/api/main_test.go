package food_test

import (
	"os"
	"testing"

	food "tools.xdoubleu.com/apps/food/api"
	"tools.xdoubleu.com/apps/food/api/internal/foodtest"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/family"
)

//nolint:gochecknoglobals //needed for tests
var testApp *food.Food

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

//nolint:gochecknoglobals //needed for tests
var familyRepo *family.Repository

func TestMain(m *testing.M) {
	testApp, testDB = foodtest.New()
	familyRepo = family.NewFamilyRepository(testDB)
	os.Exit(m.Run())
}
