// Package shoppinglisttest sets up the shopping list app on the test database.
package shoppinglisttest

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	shoppinglist "tools.xdoubleu.com/apps/shoppinglist/api"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/kit/logging"
	"tools.xdoubleu.com/internal/kit/testhelper"
	sharedmocks "tools.xdoubleu.com/internal/mocks"
	"tools.xdoubleu.com/internal/platform/family"
)

// UserID is the signed-in user of the mocked auth service.
const UserID = "4001e9cf-3fbe-4b09-863f-bd1654cfbf76"

// Migrator applies another app's migrations. The shopping list reads the
// recipes and mealplans schemas, so tests pass those apps in; apps never
// import each other.
type Migrator interface {
	ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error
}

// New returns the app on fresh schemas, and its database. upstream is applied
// first, in order.
func New(upstream ...Migrator) (*shoppinglist.ShoppingList, postgres.DB) {
	cfg := testhelper.NewTestConfig()
	db := testhelper.ConnectTestDB(cfg.DBDsn)
	app := shoppinglist.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(UserID),
		logging.NewNopLogger(), cfg, db, family.NewFamilyRepository(db),
	)

	var err error
	for _, schema := range []string{"shoppinglist", "mealplans", "recipes"} {
		if _, err = db.Exec(
			context.Background(),
			"DROP SCHEMA IF EXISTS "+schema+" CASCADE",
		); err != nil {
			panic(err)
		}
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

	for _, migrator := range append(upstream, app) {
		if err = migrator.ApplyMigrations(context.Background(), db); err != nil {
			panic(err)
		}
	}
	return app, db
}
