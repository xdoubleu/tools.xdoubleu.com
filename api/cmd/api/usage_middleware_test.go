package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/platform/middleware"
)

type usageLabelCase struct {
	name         string
	method       string
	path         string
	wantApp      string
	wantEndpoint string
	wantOK       bool
}

func TestUsageLabels(t *testing.T) {
	runUsageLabelCases(t, []usageLabelCase{
		{
			name:         "connectrpc path",
			method:       http.MethodPost,
			path:         "/recipes/recipes.v1.RecipesService/ListRecipes",
			wantApp:      "recipes",
			wantEndpoint: "RecipesService/ListRecipes",
			wantOK:       true,
		},
		{
			name:         "global connectrpc path",
			method:       http.MethodPost,
			path:         "/access.v1.AccessService/ListUsers",
			wantApp:      "global",
			wantEndpoint: "AccessService/ListUsers",
			wantOK:       true,
		},
		{
			// Bare ConnectRPC path: app comes from the proto package.
			name:         "unprefixed connectrpc path",
			method:       http.MethodPost,
			path:         "/books.v1.BooksService/ListBooks",
			wantApp:      "books",
			wantEndpoint: "BooksService/ListBooks",
			wantOK:       true,
		},
		{
			name:         "kobo token masked",
			method:       http.MethodGet,
			path:         "/books/kobo/9f8b2c1d4e5a6b7c8d9e0f1a2b3c4d5e/sync",
			wantApp:      "books",
			wantEndpoint: "kobo",
			wantOK:       true,
		},
		{
			name:         "oauth2 register sub-path",
			method:       http.MethodPost,
			path:         "/oauth2/register",
			wantApp:      "global",
			wantEndpoint: "oauth2/register",
			wantOK:       true,
		},
		{
			name:         "oauth2 authorize sub-path",
			method:       http.MethodGet,
			path:         "/oauth2/authorize",
			wantApp:      "global",
			wantEndpoint: "oauth2/authorize",
			wantOK:       true,
		},
		{
			name:         "oauth2 token sub-path",
			method:       http.MethodPost,
			path:         "/oauth2/token",
			wantApp:      "global",
			wantEndpoint: "oauth2/token",
			wantOK:       true,
		},
		{
			name:         "uuid segment masked",
			method:       http.MethodGet,
			path:         "/games/4001e9cf-3fbe-4b09-863f-bd1654cfbf76",
			wantApp:      "games",
			wantEndpoint: ":id",
			wantOK:       true,
		},
		{
			name:         "app root",
			method:       http.MethodGet,
			path:         "/books/",
			wantApp:      "books",
			wantEndpoint: "root",
			wantOK:       true,
		},
	})
}

func TestUsageLabelsSkipped(t *testing.T) {
	runUsageLabelCases(t, []usageLabelCase{
		{
			name:         "health skipped",
			method:       http.MethodGet,
			path:         "/health",
			wantApp:      "",
			wantEndpoint: "",
			wantOK:       false,
		},
		{
			name:         "version skipped",
			method:       http.MethodGet,
			path:         "/api/version",
			wantApp:      "",
			wantEndpoint: "",
			wantOK:       false,
		},
		{
			name:         "preflight skipped",
			method:       http.MethodOptions,
			path:         "/books/recipes.v1.RecipesService/ListRecipes",
			wantApp:      "",
			wantEndpoint: "",
			wantOK:       false,
		},
		{
			name:         "empty path skipped",
			method:       http.MethodGet,
			path:         "/",
			wantApp:      "",
			wantEndpoint: "",
			wantOK:       false,
		},
	})
}

func runUsageLabelCases(t *testing.T, tests []usageLabelCase) {
	t.Helper()
	appNames := map[string]bool{"books": true, "games": true, "recipes": true}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			appName, endpoint, ok := usageLabels(req, appNames)

			assert.Equal(t, tt.wantOK, ok)
			if tt.wantOK {
				assert.Equal(t, tt.wantApp, appName)
				assert.Equal(t, tt.wantEndpoint, endpoint)
			}
		})
	}
}

func TestCountingResponseWriterTotalsBody(t *testing.T) {
	rec := httptest.NewRecorder()
	w := &countingResponseWriter{ResponseWriter: rec, written: 0}

	_, err := w.Write([]byte("hello "))
	require.NoError(t, err)
	_, err = w.Write([]byte("world"))
	require.NoError(t, err)

	assert.Equal(t, int64(11), w.written)
	assert.Equal(t, "hello world", rec.Body.String())
}

// TestCountingResponseWriterPreservesStreamingInterfaces: Flusher/Hijacker
// must be forwarded.
func TestCountingResponseWriterPreservesStreamingInterfaces(t *testing.T) {
	w := &countingResponseWriter{ResponseWriter: httptest.NewRecorder(), written: 0}

	_, isFlusher := any(w).(http.Flusher)
	assert.True(t, isFlusher, "must expose http.Flusher for streaming responses")
	_, isHijacker := any(w).(http.Hijacker)
	assert.True(t, isHijacker, "must expose http.Hijacker for WebSocket upgrades")

	rec := httptest.NewRecorder()
	flushing := &countingResponseWriter{ResponseWriter: rec, written: 0}
	flushing.Flush()
	assert.True(t, rec.Flushed)

	// ResponseRecorder isn't a Hijacker; expect an error, not a panic.
	_, _, err := w.Hijack()
	require.ErrorIs(t, err, http.ErrNotSupported)
}

func TestCountingResponseWriterUnwraps(t *testing.T) {
	rec := httptest.NewRecorder()
	w := &countingResponseWriter{ResponseWriter: rec, written: 0}
	assert.Same(t, rec, w.Unwrap())
}

// TestUsageThenRequestDurationStreamsCopy: io.Copy from a reader without
// WriterTo (a zip entry) streams through the usage + duration writers.
func TestUsageThenRequestDurationStreamsCopy(t *testing.T) {
	body := strings.Repeat("section ", 1000)
	handler := testApp.usageMiddleware(middleware.RequestDuration()(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, err := io.Copy(w, struct{ io.Reader }{strings.NewReader(body)})
			assert.NoError(t, err)
		}),
	))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/books/api/book/1/webpub/res/a.xhtml", nil)
	require.NotPanics(t, func() { handler.ServeHTTP(rec, req) })
	assert.Equal(t, body, rec.Body.String())
}
