// Package recipestest sets up the recipes app on the test database.
package recipestest

import (
	"context"
	"net/http"
	"net/http/httptest"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	recipes "tools.xdoubleu.com/apps/recipes/api"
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

// New returns the app on a freshly migrated recipes schema, and its database.
func New() (*recipes.Recipes, postgres.DB) {
	cfg := testhelper.NewTestConfig()
	db := testhelper.ConnectTestDB(cfg.DBDsn)
	app := recipes.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(UserID),
		logging.NewNopLogger(),
		cfg,
		db,
		family.NewFamilyRepository(db),
	)

	// Drop the schema so the rewritten migration is applied from scratch.
	var err error
	if _, err = db.Exec(
		context.Background(),
		"DROP SCHEMA IF EXISTS recipes CASCADE",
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

	if err = app.ApplyMigrations(context.Background(), db); err != nil {
		panic(err)
	}

	return app, db
}

// NewClient serves handler and returns a recipes client for it.
func NewClient(handler http.Handler) recipesv1connect.RecipesServiceClient {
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
