package books_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"net"
	"net/http"
	"os"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	books "tools.xdoubleu.com/apps/books/api"
	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/hardcover/hardcovertest"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/objectstore"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/common/api/auth"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/gate/gatetest"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/logging"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
	"tools.xdoubleu.com/common/api/testhelper"
)

var testApp *books.Books //nolint:gochecknoglobals //needed for tests

// testHeaderAuth lets a Kobo test be the owner of its device: the device's
// token in the test maps to that owner, and the request says who it is.
type testHeaderAuth struct{ auth.Service }

func (h testHeaderAuth) TemplateAccess(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if id := r.Header.Get("X-User-Id"); id != "" {
			sharedmocks.NewMockedAuthService(id).TemplateAccess(next)(w, r)
			return
		}
		h.Service.TemplateAccess(next)(w, r)
	}
}

type koboDeviceOwner struct {
	mu    sync.Mutex
	owner map[string]string
}

//nolint:gochecknoglobals //needed for tests
var koboOwners = koboDeviceOwner{mu: sync.Mutex{}, owner: map[string]string{}}

func rememberKoboOwner(token, owner string) {
	koboOwners.mu.Lock()
	defer koboOwners.mu.Unlock()
	koboOwners.owner[token] = owner
}

func koboOwner(token string) string {
	koboOwners.mu.Lock()
	defer koboOwners.mu.Unlock()
	return koboOwners.owner[token]
}

func withTestHeaderAuth(app *books.Books) *books.Books {
	app.Auth = testHeaderAuth{app.Auth}
	return app
}

//nolint:gochecknoglobals //needed for tests
var userID = "4001e9cf-3fbe-4b09-863f-bd1654cfbf76"

//nolint:gochecknoglobals //needed for tests
var testCfg config.Config

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

//nolint:gochecknoglobals //needed for tests
var accessToken = http.Cookie{
	Name:  "accessToken",
	Value: "access",
}

var fakeStore *objectstore.FakeClient //nolint:gochecknoglobals //needed for tests

// mockWebFetch serves canned responses for ingest and feed tests.
//
//nolint:gochecknoglobals //needed for tests
var mockWebFetch *sharedmocks.MockWebFetchClient

func TestMain(m *testing.M) {
	var err error

	testCfg = testhelper.NewTestConfig()

	postgresDB := testhelper.ConnectTestDB(testCfg.DBDsn)
	testDB = postgresDB

	fakeStore = objectstore.NewFake()
	mockWebFetch = sharedmocks.NewMockWebFetchClient()
	clients := books.Clients{
		UpdateFeed:       nil,
		Wikidata:         nil,
		UniCat:           nil,
		Hardcover:        hardcovertest.NewMockHardcoverClient(),
		ObjectStore:      fakeStore,
		WebFetch:         mockWebFetch,
		KoboStoreBaseURL: "",
		PublicAPIBaseURL: "",
	}

	testApp = withTestHeaderAuth(books.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(userID),
		logging.NewNopLogger(),
		testCfg,
		postgresDB,
		clients,
	))

	err = testApp.ApplyMigrations(context.Background(), postgresDB)
	if err != nil {
		panic(err)
	}

	ensureGlobalJobRuns(postgresDB)

	// Best-effort cover fetches must fail at once, not wait on a real resolver.
	net.DefaultResolver = &net.Resolver{
		PreferGo:     true,
		StrictErrors: false,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			return nil, errors.New("tests do not resolve names")
		},
	}

	os.Exit(m.Run())
}

// ensureGlobalJobRuns creates the job_runs table, which this package's
// tests need before the global migrations run.
func ensureGlobalJobRuns(db postgres.DB) {
	ctx := context.Background()
	if _, err := db.Exec(ctx, "CREATE SCHEMA IF NOT EXISTS global"); err != nil {
		panic(err)
	}

	_, err := db.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS global.job_runs (
			id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
			job_id TEXT NOT NULL,
			started_at TIMESTAMPTZ NOT NULL,
			duration_ms BIGINT NOT NULL,
			success BOOLEAN NOT NULL,
			error TEXT
		)
	`)
	if err != nil {
		panic(err)
	}
}

func getRoutes() http.Handler {
	return gatetest.BuildMux(testApp)
}

// getRoutesWithKoboUpstream is testApp with a custom KoboStoreBaseURL, sharing
// its DB so testApp's tokens work.
func getRoutesWithKoboUpstream(t *testing.T, upstreamURL string) http.Handler {
	t.Helper()
	return gatetest.BuildMux(newAppWithKoboUpstream(t, upstreamURL))
}

// newAppWithKoboUpstream builds the app behind getRoutesWithKoboUpstream, for
// tests that also inspect its in-memory services.
func newAppWithKoboUpstream(t *testing.T, upstreamURL string) *books.Books {
	t.Helper()
	clients := books.Clients{
		UpdateFeed:       nil,
		Wikidata:         nil,
		UniCat:           nil,
		Hardcover:        hardcovertest.NewMockHardcoverClient(),
		ObjectStore:      objectstore.NewFake(),
		WebFetch:         nil,
		KoboStoreBaseURL: upstreamURL,
		PublicAPIBaseURL: "",
	}
	return withTestHeaderAuth(books.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(userID),
		logging.NewNopLogger(),
		testCfg,
		testDB,
		clients,
	))
}

func TestGetDisplayName(t *testing.T) {
	assert.Equal(t, "Books", testApp.GetDisplayName())
}

// addTestBookNoISBN adds an ISBN-less book, so each call gets its own catalog row.
func addTestBookNoISBN(t *testing.T, title string) *domain.UserBook {
	t.Helper()
	ext := services.SourceProposal{ //nolint:exhaustruct //ISBN intentionally absent
		Source:  "manual",
		Title:   title,
		Authors: []string{"Test Author"},
	}
	ub, err := testApp.TestSeeds().Services.Books.AddToLibrary(
		context.Background(),
		userID,
		ext,
		domain.StatusToRead,
		[]string{},
	)
	require.NoError(t, err)
	require.NotNil(t, ub)
	return ub
}

// testISBN is a valid ISBN-13 derived from seed: the catalog is shared and
// keyed on ISBN, so distinct books need distinct ISBNs.
func testISBN(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	digits := []byte("978")
	for _, b := range sum[:9] {
		digits = append(digits, '0'+b%10)
	}
	total := 0
	for i, d := range digits {
		weight := 1
		if i%2 == 1 {
			weight = 3
		}
		total += int(d-'0') * weight
	}
	return string(append(digits, byte('0'+(10-total%10)%10)))
}

func addTestBook(t *testing.T, title string) *domain.UserBook {
	t.Helper()
	ext := services.SourceProposal{ //nolint:exhaustruct //Index/Differs unused
		Source:      "manual",
		Title:       title,
		Authors:     []string{"Test Author"},
		ISBN13:      testISBN(title),
		CoverURL:    "https://example.com/cover.jpg",
		Description: "Test description.",
	}
	ub, err := testApp.TestSeeds().Services.Books.AddToLibrary(
		context.Background(),
		userID,
		ext,
		domain.StatusToRead,
		[]string{},
	)
	require.NoError(t, err)
	require.NotNil(t, ub)
	return ub
}

func addTestBookWithISBN(t *testing.T, title, isbn string) *domain.UserBook {
	t.Helper()
	ext := services.SourceProposal{ //nolint:exhaustruct //optional fields not needed
		Source:   "manual",
		Title:    title,
		Authors:  []string{"Coverage Author"},
		ISBN13:   isbn,
		CoverURL: "https://example.com/cover.jpg",
	}
	ub, err := testApp.TestSeeds().Services.Books.AddToLibrary(
		context.Background(), userID, ext, domain.StatusToRead, []string{},
	)
	require.NoError(t, err)
	require.NotNil(t, ub)
	return ub
}
