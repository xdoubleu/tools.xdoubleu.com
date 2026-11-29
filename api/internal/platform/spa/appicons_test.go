package spa_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/platform/spa"
)

const iconShell = `<!doctype html><html><head><title>tools.xdoubleu.com</title>` +
	`<meta name="apple-mobile-web-app-title" content="tools.xdoubleu.com" />` +
	`<link rel="manifest" href="/manifest.webmanifest" />` +
	`<link rel="icon" id="app-icon" href="/icon.svg" type="image/svg+xml" />` +
	`<link rel="apple-touch-icon" id="app-apple-icon" href="/apple-icon.png" />` +
	`</head><body></body></html>`

func iconHandler(t *testing.T, artwork string) http.Handler {
	t.Helper()
	dir := writeBuild(t)
	index := filepath.Join(dir, "index.html")
	require.NoError(t, os.WriteFile(index, []byte(iconShell), 0o600))
	if artwork != "" {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "icons"), 0o750))
		require.NoError(t,
			os.WriteFile(filepath.Join(dir, "icons", "artwork.json"), []byte(artwork), 0o600))
	}
	h, err := spa.New(spa.Config{Dir: dir}, nil) //nolint:exhaustruct // only Dir matters
	require.NoError(t, err)
	return h
}

func TestAppShell_CarriesTheAppsIconsAndManifest(t *testing.T) {
	h := iconHandler(t, `{"feeds":"Feeds & co"}`)

	for _, target := range []string{"/feeds", "/feeds/stats"} {
		body := get(t, h, target).Body.String()
		assert.Contains(t, body, `href="/manifest/feeds.webmanifest"`)
		assert.Contains(t, body, `href="/icons/feeds.svg"`)
		assert.Contains(t, body, `href="/icons/feeds-apple.png"`)
		assert.Contains(t, body, `content="Feeds &amp; co"`)
		assert.NotContains(t, body, `"/icon.svg"`)
	}
}

func TestAppShell_OtherRoutesKeepTheSuiteShell(t *testing.T) {
	h := iconHandler(t, `{"feeds":"Feeds"}`)

	for _, target := range []string{"/", "/movies", "/feedsx"} {
		assert.Equal(t, iconShell, get(t, h, target).Body.String(), target)
	}
}

func TestAppShell_WithoutArtworkListKeepsTheSuiteShell(t *testing.T) {
	assert.Equal(t, iconShell, get(t, iconHandler(t, ""), "/feeds").Body.String())
	assert.Equal(t, iconShell, get(t, iconHandler(t, "not json"), "/feeds").Body.String())
}

func TestAppManifest(t *testing.T) {
	h := iconHandler(t, `{"feeds":"Feeds"}`)

	rec := get(t, h, "/manifest/feeds.webmanifest")

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "manifest+json")
	body := rec.Body.String()
	assert.Contains(t, body, `"name":"Feeds"`)
	assert.Contains(t, body, `"start_url":"/feeds"`)
	assert.Contains(t, body, `"scope":"/feeds"`)
	assert.Contains(t, body, `"src":"/icons/feeds-512.png"`)
}

func TestAppManifest_UnknownAppIs404(t *testing.T) {
	h := iconHandler(t, `{"feeds":"Feeds"}`)

	assert.Equal(t, http.StatusNotFound, get(t, h, "/manifest/nope.webmanifest").Code)
	assert.Equal(t, http.StatusNotFound, get(t, h, "/manifest/a/feeds.webmanifest").Code)
}
