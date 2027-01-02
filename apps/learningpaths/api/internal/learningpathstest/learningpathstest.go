// Package learningpathstest sets up the learning paths app on the test database.
package learningpathstest

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	"tools.xdoubleu.com/common/api/config"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/logging"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
	"tools.xdoubleu.com/common/api/testhelper"
)

// UserID is the signed-in user of the mocked auth service.
const UserID = "4001e9cf-3fbe-4b09-863f-bd1654cfbf76"

// Config is the test configuration the app is built with.
func Config() config.Config {
	cfg := testhelper.NewTestConfig()
	cfg.EmailInboundDomain = "mail.example.com"
	return cfg
}

// New returns the app on a fresh learningpaths schema, and its database. books
// and feeds may be nil for tests that link no resources.
func New(
	books learningpaths.BookLookup,
	feeds learningpaths.FeedItemLookup,
) (*learningpaths.LearningPaths, postgres.DB) {
	cfg := Config()
	db := testhelper.ConnectTestDB(cfg.DBDsn)
	app := learningpaths.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(UserID),
		logging.NewNopLogger(),
		cfg,
		db,
		books,
		feeds,
	)

	// Drop the schema so the rewritten migration is applied from scratch.
	if _, err := db.Exec(
		context.Background(),
		"DROP SCHEMA IF EXISTS learningpaths CASCADE",
	); err != nil {
		panic(err)
	}
	if err := app.ApplyMigrations(context.Background(), db); err != nil {
		panic(err)
	}
	return app, db
}

// WithUser returns ctx carrying user.
func WithUser(ctx context.Context, user *shareddomain.User) context.Context {
	return context.WithValue(ctx, constants.UserContextKey, user)
}

// SeedPath inserts a path with one module and item for owner.
func SeedPath(t *testing.T, db postgres.DB, owner string) (uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()

	var pathID uuid.UUID
	require.NoError(t, db.QueryRow(ctx, `
		INSERT INTO learningpaths.learning_paths (user_id, title)
		VALUES ($1, $2) RETURNING id`,
		owner, "Learn Go",
	).Scan(&pathID))

	var moduleID uuid.UUID
	require.NoError(t, db.QueryRow(ctx, `
		INSERT INTO learningpaths.modules (learning_path_id, title, sort_order)
		VALUES ($1, 'M1', 0) RETURNING id`,
		pathID,
	).Scan(&moduleID))

	var itemID uuid.UUID
	require.NoError(t, db.QueryRow(ctx, `
		INSERT INTO learningpaths.items (module_id, type, description, sort_order)
		VALUES ($1, 'do', 'practice', 0) RETURNING id`,
		moduleID,
	).Scan(&itemID))
	return pathID, itemID
}
