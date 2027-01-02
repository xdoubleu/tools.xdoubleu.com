//nolint:exhaustruct // sparse fixtures
package learningpaths_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	books "tools.xdoubleu.com/apps/books/api"
	"tools.xdoubleu.com/apps/books/api/bookstest"
	feeds "tools.xdoubleu.com/apps/feeds/api"
	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	"tools.xdoubleu.com/apps/learningpaths/api/wiring"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/gate/gatetest"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/logging"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
	"tools.xdoubleu.com/common/api/testhelper"
)

//nolint:gochecknoglobals //needed for tests
var (
	testApp   *learningpaths.LearningPaths
	testBooks *books.Books
	testFeeds *feeds.Feeds
	testDB    postgres.DB
	testCfg   config.Config
	userID    = "4001e9cf-3fbe-4b09-863f-bd1654cfbf76"
)

func TestMain(m *testing.M) {
	testCfg = testhelper.NewTestConfig()
	testCfg.EmailInboundDomain = "mail.example.com"

	postgresDB := testhelper.ConnectTestDB(testCfg.DBDsn)
	testDB = postgresDB

	auth := sharedmocks.NewMockedAuthService(userID)
	logger := logging.NewNopLogger()

	testBooks = books.NewInner(
		context.Background(),
		auth,
		logger,
		testCfg,
		postgresDB,
		books.Clients{
			UpdateFeed:       nil,
			Wikidata:         nil,
			UniCat:           nil,
			Hardcover:        nil,
			ObjectStore:      bookstest.NewObjectStore(),
			WebFetch:         sharedmocks.NewMockWebFetchClient(),
			KoboStoreBaseURL: "",
			PublicAPIBaseURL: "",
		},
	)
	if err := testBooks.ApplyMigrations(context.Background(), postgresDB); err != nil {
		panic(err)
	}

	testFeeds = feeds.NewInner(
		context.Background(),
		auth,
		logger,
		testCfg,
		postgresDB,
		sharedmocks.NewMockWebFetchClient(),
		nil,
	)
	if err := testFeeds.ApplyMigrations(context.Background(), postgresDB); err != nil {
		panic(err)
	}

	testApp = learningpaths.New(
		context.Background(),
		auth,
		logger,
		testCfg,
		postgresDB,
		wiring.LearningBooks(testBooks),
		wiring.LearningFeeds(testFeeds),
	)

	// Drop the schema so the rewritten migration is applied from scratch.
	if _, err := postgresDB.Exec(
		context.Background(),
		"DROP SCHEMA IF EXISTS learningpaths CASCADE",
	); err != nil {
		panic(err)
	}

	if err := testApp.ApplyMigrations(context.Background(), postgresDB); err != nil {
		panic(err)
	}

	os.Exit(m.Run())
}

type bookPort struct{ learningpaths.BookLookup }

func (bookPort) SearchBooks(
	context.Context, string, string,
) ([]learningpaths.LinkChoice, error) {
	return nil, nil
}

type feedPort struct{ learningpaths.FeedItemLookup }

func (feedPort) SearchFeedItems(
	context.Context, string, string,
) ([]learningpaths.LinkChoice, error) {
	return nil, nil
}

func getRoutes() http.Handler {
	app := learningpaths.NewStandalone(
		context.Background(),
		sharedmocks.NewMockedAuthService(userID),
		logging.NewNopLogger(),
		testDB,
		testCfg,
		learningpaths.Elsewhere{
			Books: bookPort{wiring.LearningBooks(testBooks)},
			Feeds: feedPort{wiring.LearningFeeds(testFeeds)},
		},
	)
	return gatetest.BuildMux(app)
}

func sendJSON(
	t *testing.T, method, path string, in any,
) (int, []byte) {
	t.Helper()
	var sent io.Reader = http.NoBody
	if in != nil {
		raw, err := json.Marshal(in)
		require.NoError(t, err)
		sent = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, path, sent)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	getRoutes().ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func wantJSON[T any](
	t *testing.T, wantStatus int, method, path string, in any,
) T {
	t.Helper()
	status, raw := sendJSON(t, method, path, in)
	require.Equal(t, wantStatus, status, string(raw))
	var out T
	require.NoError(t, json.Unmarshal(raw, &out), string(raw))
	return out
}

func pathBody(title string) map[string]any {
	return map[string]any{
		"title": title, "goal": "", "routine": "",
		"modules": []any{}, "resources": []any{},
	}
}

func TestGetDisplayName(t *testing.T) {
	assert.Equal(t, "Learning Paths", testApp.GetDisplayName())
}

func TestStartAndShutdown(t *testing.T) {
	require.NoError(t, testApp.Start())
	require.NoError(t, testApp.Shutdown(context.Background()))
}
