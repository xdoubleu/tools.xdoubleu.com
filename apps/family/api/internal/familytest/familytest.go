// Package familytest sets up Family on the test database.
package familytest

import (
	"context"

	family "tools.xdoubleu.com/apps/family/api"
	"tools.xdoubleu.com/apps/family/api/internal/services"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/logging"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
	"tools.xdoubleu.com/common/api/testhelper"
)

// New returns the app on a freshly migrated family schema, and its database.
func New() (*family.Family, postgres.DB) {
	return NewWithMail(nil)
}

// NewWithMail returns the app on a freshly migrated family schema, sending
// invite mail through mailer.
func NewWithMail(mailer services.Mailer) (*family.Family, postgres.DB) {
	cfg := testhelper.NewTestConfig()
	db := testhelper.ConnectTestDB(cfg.DBDsn)
	ctx := context.Background()
	app := family.New(
		ctx, sharedmocks.NewMockedAuthService(""), logging.NewNopLogger(), cfg, db, mailer,
	)

	if _, err := db.Exec(ctx, "DROP SCHEMA IF EXISTS family CASCADE"); err != nil {
		panic(err)
	}
	if err := app.ApplyMigrations(ctx, db); err != nil {
		panic(err)
	}
	return app, db
}
