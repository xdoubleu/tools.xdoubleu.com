// Package foodtest sets up the food app on the test database.
package foodtest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/require"

	food "tools.xdoubleu.com/apps/food/api"
	"tools.xdoubleu.com/gen/mealplans/v1/mealplansv1connect"
	"tools.xdoubleu.com/gen/recipes/v1/recipesv1connect"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/logging"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/family"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/testhelper"
)

// UserID is the signed-in user of the mocked auth service.
const UserID = "4001e9cf-3fbe-4b09-863f-bd1654cfbf76"

// New returns the app on fresh schemas, and its database.
func New() (*food.Food, postgres.DB) {
	cfg := testhelper.NewTestConfig()
	db := testhelper.ConnectTestDB(cfg.DBDsn)
	app := NewFor(db, UserID)

	for _, schema := range []string{"shoppinglist", "mealplans", "recipes"} {
		if _, err := db.Exec(
			context.Background(),
			"DROP SCHEMA IF EXISTS "+schema+" CASCADE",
		); err != nil {
			panic(err)
		}
	}

	// Tests share one database; ensure global.families exists.
	if _, err := db.Exec(context.Background(), `
		CREATE SCHEMA IF NOT EXISTS global;
		CREATE TABLE IF NOT EXISTS global.families (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			created_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE TABLE IF NOT EXISTS global.family_members (
			user_id TEXT PRIMARY KEY,
			family_id UUID NOT NULL REFERENCES global.families (id) ON DELETE CASCADE,
			joined_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			display_name TEXT NOT NULL DEFAULT ''
		)`); err != nil {
		panic(err)
	}

	if err := app.ApplyMigrations(context.Background(), db); err != nil {
		panic(err)
	}
	return app, db
}

// NewFor returns the app with user signed in, on a database that New prepared.
func NewFor(db postgres.DB, user string) *food.Food {
	return food.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(user),
		logging.NewNopLogger(), testhelper.NewTestConfig(), db,
		family.NewFamilyRepository(db),
	)
}

// NewRecipesClient serves handler and returns a recipes client for it.
func NewRecipesClient(handler http.Handler) recipesv1connect.RecipesServiceClient {
	ts := httptest.NewServer(handler)
	return recipesv1connect.NewRecipesServiceClient(
		connect.NewClient(
			connecthttp.NewTransport(
				http.DefaultClient,
				ts.URL,
				connecthttp.WithReadMaxBytes(0),
			),
		),
	)
}

// WithUser returns ctx carrying user.
func WithUser(ctx context.Context, user *shareddomain.User) context.Context {
	return context.WithValue(ctx, constants.UserContextKey, user)
}

// NewMealPlansClient serves handler and returns a meal plans client for it.
func NewMealPlansClient(
	handler http.Handler,
) mealplansv1connect.MealPlansServiceClient {
	ts := httptest.NewServer(handler)
	return mealplansv1connect.NewMealPlansServiceClient(
		connect.NewClient(
			connecthttp.NewTransport(
				http.DefaultClient,
				ts.URL,
				connecthttp.WithReadMaxBytes(0),
			),
		),
	)
}

// CreatePlan inserts a plan via SQL, bypassing ListPlans auto-creation.
func CreatePlan(t *testing.T, db postgres.DB, name string) string {
	t.Helper()
	familyID, err := family.NewFamilyRepository(db).
		EnsureFamily(context.Background(), UserID)
	require.NoError(t, err)

	var id string
	err = db.QueryRow(context.Background(), `
		INSERT INTO mealplans.plans (owner_user_id, family_id, name)
		VALUES ($1, $2, $3)
		RETURNING id::text`,
		UserID, familyID, name,
	).Scan(&id)
	require.NoError(t, err)
	return id
}
