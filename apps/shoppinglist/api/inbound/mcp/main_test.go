package mcp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	mealplans "tools.xdoubleu.com/apps/mealplans/api"
	recipes "tools.xdoubleu.com/apps/recipes/api"
	shoppinglist "tools.xdoubleu.com/apps/shoppinglist/api"
	"tools.xdoubleu.com/apps/shoppinglist/api/internal/shoppinglisttest"
	shoppinglistv1 "tools.xdoubleu.com/gen/shoppinglist/v1"
	"tools.xdoubleu.com/gen/shoppinglist/v1/shoppinglistv1connect"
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

func newShoppingClient(t *testing.T) shoppinglistv1connect.ShoppingListServiceClient {
	t.Helper()
	ts := httptest.NewServer(getRoutes())
	t.Cleanup(ts.Close)
	return shoppinglistv1connect.NewShoppingListServiceClient(
		connect.NewClient(connecthttp.NewTransport(
			http.DefaultClient,
			ts.URL,
			connecthttp.WithReadMaxBytes(0),
		)),
	)
}

func createTestPlan(t *testing.T, name string) uuid.UUID {
	t.Helper()
	familyID, err := familyRepo.EnsureFamily(context.Background(), userID)
	require.NoError(t, err)

	var id uuid.UUID
	err = testDB.QueryRow(context.Background(), `
		INSERT INTO mealplans.plans (owner_user_id, family_id, name)
		VALUES ($1, $2, $3) RETURNING id`,
		userID, familyID, name,
	).Scan(&id)
	require.NoError(t, err)
	return id
}

func deletePlan(t *testing.T, planID uuid.UUID) {
	t.Helper()
	_, err := testDB.Exec(
		context.Background(),
		"DELETE FROM mealplans.plans WHERE id = $1",
		planID,
	)
	require.NoError(t, err)
}

func createCategory(
	t *testing.T,
	client shoppinglistv1connect.ShoppingListServiceClient,
	name string,
) *shoppinglistv1.Category {
	t.Helper()
	resp, err := client.CreateCategory(
		t.Context(),
		&shoppinglistv1.CreateCategoryRequest{Name: name},
	)
	require.NoError(t, err)
	return resp.Category
}

func createStore(
	t *testing.T,
	client shoppinglistv1connect.ShoppingListServiceClient,
	name string,
) *shoppinglistv1.Store {
	t.Helper()
	resp, err := client.CreateStore(
		t.Context(),
		&shoppinglistv1.CreateStoreRequest{Name: name},
	)
	require.NoError(t, err)
	return resp.Store
}
