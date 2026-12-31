package books_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	books "tools.xdoubleu.com/apps/books/api"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/objectstore"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/apps/books/api/internal/services/storage"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/service"
)

// hangingObjectStore blocks Exists until the context is cancelled.
type hangingObjectStore struct {
	storage.ObjectStore
}

func (h hangingObjectStore) Exists(ctx context.Context, _ string) (bool, error) {
	<-ctx.Done()
	return false, ctx.Err()
}

// buildCoverApp creates an app with its own fake store.
func buildCoverApp(t *testing.T) (*books.Books, *objectstore.FakeClient) {
	t.Helper()
	store := objectstore.NewFake()
	clients := books.Clients{
		UpdateFeed:       nil,
		Wikidata:         nil,
		UniCat:           nil,
		WebFetch:         nil,
		Hardcover:        nil,
		ObjectStore:      store,
		KoboStoreBaseURL: "",
		PublicAPIBaseURL: "http://api.test",
	}
	app := books.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(userID),
		logging.NewNopLogger(),
		testCfg,
		testDB,
		clients,
	)
	return app, store
}

// TestGetBookCover_CacheHit checks a cached cover returns a presigned URL.
func TestGetBookCover_CacheHit(t *testing.T) {
	ub := addTestBook(t, "CoverCacheHitBook")
	app, store := buildCoverApp(t)

	coverKey := "books/" + ub.BookID.String() + "/cover.jpg"
	require.NoError(t, store.Put(
		context.Background(),
		coverKey,
		bytes.NewReader([]byte("img")),
		3,
		"image/jpeg",
	))

	result, err := app.TestSeeds().Services.Books.GetBookCover(
		context.Background(),
		ub.BookID,
	)
	require.NoError(t, err)
	assert.Contains(t, result.URL, coverKey)
}

// TestGetBookCover_NotCached checks ErrCoverNotFound without a cover.
func TestGetBookCover_NotCached(t *testing.T) {
	ub := addTestBook(t, "CoverNotCachedBook")
	app, _ := buildCoverApp(t)

	_, err := app.TestSeeds().Services.Books.GetBookCover(
		context.Background(),
		ub.BookID,
	)
	require.Error(t, err)
	assert.ErrorIs(t, err, services.ErrCoverNotFound)
}

// TestGetBookCover_SelfHealsOnMiss: a CoverURL without an R2 object is refetched.
func TestGetBookCover_SelfHealsOnMiss(t *testing.T) {
	imgServer := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("\xff\xd8\xffself-healed-cover-bytes"))
		},
	))
	defer imgServer.Close()

	app, store := buildCoverApp(t)
	ub, err := app.TestSeeds().Services.Books.AddToLibrary(
		context.Background(),
		userID,
		services.SourceProposal{ //nolint:exhaustruct //Index/Differs unused
			Source:   "manual",
			Title:    "SelfHealCoverBook",
			Authors:  []string{"Test Author"},
			CoverURL: imgServer.URL,
		},
		"to-read",
		[]string{},
	)
	require.NoError(t, err)

	coverKey := "books/" + ub.BookID.String() + "/cover.jpg"
	require.NoError(t, store.Delete(context.Background(), coverKey))
	_, cached := store.GetContent(coverKey)
	require.False(t, cached, "precondition: cache should be empty after delete")

	result, err := app.TestSeeds().Services.Books.GetBookCover(
		context.Background(),
		ub.BookID,
	)
	require.NoError(t, err)
	assert.Contains(t, result.URL, coverKey)

	data, cached := store.GetContent(coverKey)
	require.True(t, cached, "cover should be re-cached after self-heal")
	assert.Equal(t, "\xff\xd8\xffself-healed-cover-bytes", string(data))
}

// TestGetBookCover_UnknownBook checks ErrCoverNotFound for an unknown ID.
func TestGetBookCover_UnknownBook(t *testing.T) {
	app, _ := buildCoverApp(t)

	nonExistentID := uuid.New()
	_, err := app.TestSeeds().Services.Books.GetBookCover(
		context.Background(),
		nonExistentID,
	)
	require.Error(t, err)
	assert.ErrorIs(t, err, services.ErrCoverNotFound)
}

// TestCoverHandler_Hit checks the image is served with a long-lived cache.
func TestCoverHandler_Hit(t *testing.T) {
	ub := addTestBook(t, "CoverHandlerHitBook")
	app, store := buildCoverApp(t)

	coverKey := "books/" + ub.BookID.String() + "/cover.jpg"
	require.NoError(t, store.Put(
		context.Background(),
		coverKey,
		bytes.NewReader([]byte("img")),
		3,
		"image/jpeg",
	))

	mux := gatetest.BuildMux(app)
	req := httptest.NewRequest(
		http.MethodGet,
		"/books/api/cover/"+ub.BookID.String(),
		nil,
	)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "img", w.Body.String())
	assert.Contains(t, w.Header().Get("Cache-Control"), "immutable")
}

// TestCoverHandler_NotFound checks the 404 without a cover.
func TestCoverHandler_NotFound(t *testing.T) {
	app, _ := buildCoverApp(t)
	ub := addTestBook(t, "CoverHandlerMissingBook")

	mux := gatetest.BuildMux(app)
	req := httptest.NewRequest(
		http.MethodGet,
		"/books/api/cover/"+ub.BookID.String(),
		nil,
	)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

// TestCoverHandler_InvalidID checks the 400 on bad input.
func TestCoverHandler_InvalidID(t *testing.T) {
	mux := getRoutes()
	req := httptest.NewRequest(http.MethodGet, "/books/api/cover/not-a-uuid", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// TestCoverHandler_HangingObjectStoreFailsFast: a stalled R2 call must not
// hang the handler past the write timeout.
func TestCoverHandler_HangingObjectStoreFailsFast(t *testing.T) {
	ub := addTestBook(t, "CoverHandlerHangingStoreBook")

	clients := books.Clients{
		UpdateFeed:       nil,
		Wikidata:         nil,
		UniCat:           nil,
		WebFetch:         nil,
		Hardcover:        nil,
		ObjectStore:      hangingObjectStore{ObjectStore: objectstore.NewFake()},
		KoboStoreBaseURL: "",
		PublicAPIBaseURL: "http://api.test",
	}
	app := books.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(userID),
		logging.NewNopLogger(),
		testCfg,
		testDB,
		clients,
	)

	mux := gatetest.BuildMux(app)
	req := httptest.NewRequest(
		http.MethodGet,
		"/books/api/cover/"+ub.BookID.String(),
		nil,
	)
	w := httptest.NewRecorder()

	start := time.Now()
	mux.ServeHTTP(w, req)
	elapsed := time.Since(start)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Less(t, elapsed, 9*time.Second, "must fail fast, not hang")
}

// TestAddToLibrary_CachesCoverEagerly checks the cover is fetched on add.
func TestAddToLibrary_CachesCoverEagerly(t *testing.T) {
	imgServer := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("\xff\xd8\xffeager-cover-bytes"))
		},
	))
	defer imgServer.Close()

	app, store := buildCoverApp(t)
	ub, err := app.TestSeeds().Services.Books.AddToLibrary(
		context.Background(),
		userID,
		services.SourceProposal{ //nolint:exhaustruct //Index/Differs unused
			Source:   "manual",
			Title:    "EagerCoverBook",
			Authors:  []string{"Test Author"},
			CoverURL: imgServer.URL,
		},
		"to-read",
		[]string{},
	)
	require.NoError(t, err)

	coverKey := "books/" + ub.BookID.String() + "/cover.jpg"
	data, cached := store.GetContent(coverKey)
	require.True(t, cached, "cover should be cached in R2 right after add")
	assert.Equal(t, "\xff\xd8\xffeager-cover-bytes", string(data))
}

// TestAddToLibrary_CoverFetchFailure_DoesNotBlockAdd checks the add succeeds.
func TestAddToLibrary_CoverFetchFailure_DoesNotBlockAdd(t *testing.T) {
	app, store := buildCoverApp(t)
	ub, err := app.TestSeeds().Services.Books.AddToLibrary(
		context.Background(),
		userID,
		services.SourceProposal{ //nolint:exhaustruct //Index/Differs unused
			Source:   "manual",
			Title:    "BadCoverURLBook",
			Authors:  []string{"Test Author"},
			CoverURL: "http://127.0.0.1:1/unreachable.jpg",
		},
		"to-read",
		[]string{},
	)
	require.NoError(t, err)

	coverKey := "books/" + ub.BookID.String() + "/cover.jpg"
	_, cached := store.GetContent(coverKey)
	assert.False(t, cached, "no cover should be cached when the fetch fails")
}

// TestEnsureCoverCached_AlreadyCached: an R2 hit returns true without a fetch.
func TestEnsureCoverCached_AlreadyCached(t *testing.T) {
	ub := addTestBook(t, "EnsureCachedHitBook")
	app, store := buildCoverApp(t)
	coverKey := "books/" + ub.BookID.String() + "/cover.jpg"
	require.NoError(t, store.Put(
		context.Background(), coverKey,
		bytes.NewReader([]byte("img")), 3, "image/jpeg",
	))

	ok, err := app.TestSeeds().Services.Books.EnsureCoverCached(
		context.Background(),
		ub.BookID,
	)
	require.NoError(t, err)
	assert.True(t, ok)
}

// TestEnsureCoverCached_CachesMissing: a CoverURL without an R2 object is fetched.
func TestEnsureCoverCached_CachesMissing(t *testing.T) {
	imgServer := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("\xff\xd8\xffwarm-cover"))
		},
	))
	defer imgServer.Close()

	app, store := buildCoverApp(t)
	ub, err := app.TestSeeds().Services.Books.AddToLibrary(
		context.Background(),
		userID,
		services.SourceProposal{ //nolint:exhaustruct //Index/Differs unused
			Source:   "manual",
			Title:    "EnsureCachedMissBook",
			Authors:  []string{"Test Author"},
			CoverURL: imgServer.URL,
		},
		"to-read",
		[]string{},
	)
	require.NoError(t, err)

	coverKey := "books/" + ub.BookID.String() + "/cover.jpg"
	require.NoError(t, store.Delete(context.Background(), coverKey))
	_, cached := store.GetContent(coverKey)
	require.False(t, cached, "precondition: cover should be missing")

	ok, err := app.TestSeeds().Services.Books.EnsureCoverCached(
		context.Background(),
		ub.BookID,
	)
	require.NoError(t, err)
	assert.True(t, ok)
	_, cached = store.GetContent(coverKey)
	assert.True(t, cached, "cover should be cached after EnsureCoverCached")
}

// TestEnsureCoverCached_NoCoverReturnsFalse: a book with no cover URL is a no-op.
func TestEnsureCoverCached_NoCoverReturnsFalse(t *testing.T) {
	ub := addTestBookNoISBN(t, "EnsureCachedNoCoverBook")
	app, _ := buildCoverApp(t)

	ok, err := app.TestSeeds().Services.Books.EnsureCoverCached(
		context.Background(),
		ub.BookID,
	)
	require.NoError(t, err)
	assert.False(t, ok)
}

// TestEnableKoboSync_CoverFetchFailure_StillEnables: a cover that fails to
// warm must not block enabling kobo-sync.
func TestEnableKoboSync_CoverFetchFailure_StillEnables(t *testing.T) {
	app, store := buildCoverApp(t)
	ub, err := app.TestSeeds().Services.Books.AddToLibrary(
		context.Background(),
		userID,
		services.SourceProposal{ //nolint:exhaustruct //Index/Differs unused
			Source:   "manual",
			Title:    "EnableWarmFailBook",
			Authors:  []string{"Test Author"},
			CoverURL: "http://127.0.0.1:1/unreachable.jpg",
		},
		"to-read",
		[]string{},
	)
	require.NoError(t, err)

	require.NoError(t, app.TestSeeds().Services.Books.EnableKoboSync(
		context.Background(), userID, ub.BookID,
	))

	coverKey := "books/" + ub.BookID.String() + "/cover.jpg"
	_, cached := store.GetContent(coverKey)
	assert.False(t, cached,
		"a cover that fails to warm must not block enabling kobo-sync")
}

// TestEnableKoboSync_WarmsCover: enabling kobo-sync caches the book's cover so
// the device's first cover fetch is a fast R2 hit.
func TestEnableKoboSync_WarmsCover(t *testing.T) {
	imgServer := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("\xff\xd8\xffenable-warm"))
		},
	))
	defer imgServer.Close()

	app, store := buildCoverApp(t)
	ub, err := app.TestSeeds().Services.Books.AddToLibrary(
		context.Background(),
		userID,
		services.SourceProposal{ //nolint:exhaustruct //Index/Differs unused
			Source:   "manual",
			Title:    "EnableWarmBook",
			Authors:  []string{"Test Author"},
			CoverURL: imgServer.URL,
		},
		"to-read",
		[]string{},
	)
	require.NoError(t, err)

	coverKey := "books/" + ub.BookID.String() + "/cover.jpg"
	require.NoError(t, store.Delete(context.Background(), coverKey))
	_, cached := store.GetContent(coverKey)
	require.False(t, cached, "precondition: cover removed from cache")

	require.NoError(t, app.TestSeeds().Services.Books.EnableKoboSync(
		context.Background(), userID, ub.BookID,
	))

	_, cached = store.GetContent(coverKey)
	assert.True(t, cached, "enabling kobo-sync must warm the book's cover")
}

// TestCovers checks a server that only shows covers serves nothing else of Books.
func TestCovers(t *testing.T) {
	app, _ := buildCoverApp(t)
	mux := http.NewServeMux()
	router := gate.New(mux, app.Logger, service.Visitor{}, access.Of("books"))
	app.Covers("books", router)

	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/books/api/cover/no-id", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Len(t, router.Routes(), 1)
}
