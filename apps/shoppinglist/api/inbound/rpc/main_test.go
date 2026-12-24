package rpc_test

import (
	"context"
	"net/http"
	"os"
	"testing"

	mealplans "tools.xdoubleu.com/apps/mealplans/api"
	recipes "tools.xdoubleu.com/apps/recipes/api"
	shoppinglist "tools.xdoubleu.com/apps/shoppinglist/api"
	"tools.xdoubleu.com/apps/shoppinglist/api/internal/shoppinglisttest"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/kit/logging"
	"tools.xdoubleu.com/internal/kit/testhelper"
	sharedmocks "tools.xdoubleu.com/internal/mocks"
	"tools.xdoubleu.com/internal/platform/family"
)

//nolint:gochecknoglobals //needed for tests
var testApp *shoppinglist.ShoppingList

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

//nolint:gochecknoglobals //needed for tests
var familyRepo *family.Repository

const userID = shoppinglisttest.UserID

func upstreamApps() []shoppinglisttest.Migrator {
	cfg := testhelper.NewTestConfig()
	db := testhelper.ConnectTestDB(cfg.DBDsn)
	auth := sharedmocks.NewMockedAuthService(userID)
	families := family.NewFamilyRepository(db)
	return []shoppinglisttest.Migrator{
		recipes.New(
			context.Background(), auth, logging.NewNopLogger(), cfg, db, families,
		),
		mealplans.New(
			context.Background(), auth, logging.NewNopLogger(), cfg, db, families,
		),
	}
}

func TestMain(m *testing.M) {
	testApp, testDB = shoppinglisttest.New(upstreamApps()...)
	familyRepo = family.NewFamilyRepository(testDB)
	os.Exit(m.Run())
}

func getRoutes() http.Handler {
	return testhelper.BuildMux(testApp)
}
