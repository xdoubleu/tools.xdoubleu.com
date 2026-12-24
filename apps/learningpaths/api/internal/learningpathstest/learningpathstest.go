// Package learningpathstest sets up the learning paths app on the test database.
package learningpathstest

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	lpdb "tools.xdoubleu.com/apps/learningpaths/api/internal/outbound/postgres"
	"tools.xdoubleu.com/gen/learningpaths/v1/learningpathsv1connect"
	"tools.xdoubleu.com/internal/config"
	shareddomain "tools.xdoubleu.com/internal/domain"
	"tools.xdoubleu.com/internal/kit/constants"
	"tools.xdoubleu.com/internal/kit/crypto"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/kit/logging"
	"tools.xdoubleu.com/internal/kit/testhelper"
	sharedmocks "tools.xdoubleu.com/internal/mocks"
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
	sealer, err := crypto.New(cfg.EncryptionKey)
	if err != nil {
		panic(err)
	}
	app := learningpaths.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(UserID),
		logging.NewNopLogger(),
		cfg,
		db,
		sealer,
		books,
		feeds,
	)

	// Drop the schema so the rewritten migration is applied from scratch.
	if _, err = db.Exec(
		context.Background(),
		"DROP SCHEMA IF EXISTS learningpaths CASCADE",
	); err != nil {
		panic(err)
	}
	if err = app.ApplyMigrations(context.Background(), db); err != nil {
		panic(err)
	}
	return app, db
}

// NewClient serves handler and returns a learning paths client for it.
func NewClient(
	handler http.Handler,
) learningpathsv1connect.LearningPathsServiceClient {
	return learningpathsv1connect.NewLearningPathsServiceClient(serve(handler))
}

// NewTodoistClient serves handler and returns a Todoist client for it.
func NewTodoistClient(
	handler http.Handler,
) learningpathsv1connect.TodoistServiceClient {
	return learningpathsv1connect.NewTodoistServiceClient(serve(handler))
}

func serve(handler http.Handler) *connect.Client {
	ts := httptest.NewServer(handler)
	return connect.NewClient(connecthttp.NewTransport(
		http.DefaultClient,
		ts.URL,
		connecthttp.WithReadMaxBytes(0),
	))
}

// WithUser returns ctx carrying user.
func WithUser(ctx context.Context, user *shareddomain.User) context.Context {
	return context.WithValue(ctx, constants.UserContextKey, user)
}

// ConnectError returns err as an RPC error.
func ConnectError(err error) *connect.Error {
	target := &connect.Error{}
	_ = errors.As(err, &target)
	return target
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

// SeedTodoistConnection connects UserID to Todoist with requestedScope.
func SeedTodoistConnection(t *testing.T, db postgres.DB, requestedScope string) {
	t.Helper()
	testSealer, err := crypto.New(Config().EncryptionKey)
	require.NoError(t, err)
	repo := lpdb.New(db, testSealer).OAuthConnections

	//nolint:exhaustruct //other fields unused by this test
	tok := &oauth2.Token{AccessToken: "seeded-access-token"}
	require.NoError(t, repo.Upsert(
		t.Context(), UserID, shareddomain.OAuthProviderTodoist, tok, requestedScope,
	))
	t.Cleanup(func() {
		_ = repo.Delete(t.Context(), UserID, shareddomain.OAuthProviderTodoist)
	})
}
