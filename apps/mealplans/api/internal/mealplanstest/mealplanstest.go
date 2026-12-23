// Package mealplanstest sets up the meal plans app on the test database.
package mealplanstest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	mealplans "tools.xdoubleu.com/apps/mealplans/api"
	"tools.xdoubleu.com/gen/mealplans/v1/mealplansv1connect"
	shareddomain "tools.xdoubleu.com/internal/domain"
	"tools.xdoubleu.com/internal/kit/constants"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/kit/logging"
	"tools.xdoubleu.com/internal/kit/testhelper"
	sharedmocks "tools.xdoubleu.com/internal/mocks"
	"tools.xdoubleu.com/internal/platform/family"
)

// UserID is the signed-in user of the mocked auth service.
const UserID = "4001e9cf-3fbe-4b09-863f-bd1654cfbf76"

// Migrator applies another app's migrations. Meal plans read the recipes
// schema, so tests pass that app in; apps never import each other.
type Migrator interface {
	ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error
}

// New returns the app on fresh mealplans and recipes schemas, and its database.
func New(recipes Migrator) (*mealplans.MealPlans, postgres.DB) {
	cfg := testhelper.NewTestConfig()
	db := testhelper.ConnectTestDB(cfg.DBDsn)
	app := mealplans.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(UserID),
		logging.NewNopLogger(),
		cfg,
		db,
		family.NewFamilyRepository(db),
	)

	var err error

	// Drop both schemas so migrations run fresh and in the correct order.
	if _, err = db.Exec(
		context.Background(),
		"DROP SCHEMA IF EXISTS mealplans CASCADE; DROP SCHEMA IF EXISTS recipes CASCADE",
	); err != nil {
		panic(err)
	}

	// Tests share one database; ensure global.families exists.
	if _, err = db.Exec(context.Background(), `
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

	if err = recipes.ApplyMigrations(context.Background(), db); err != nil {
		panic(err)
	}
	if err = app.ApplyMigrations(context.Background(), db); err != nil {
		panic(err)
	}
	return app, db
}

// NewClient serves handler and returns a meal plans client for it.
func NewClient(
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

// WithUser returns ctx carrying user.
func WithUser(ctx context.Context, user *shareddomain.User) context.Context {
	return context.WithValue(ctx, constants.UserContextKey, user)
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
