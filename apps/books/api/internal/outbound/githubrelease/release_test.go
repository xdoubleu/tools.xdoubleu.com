package githubrelease_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/githubrelease"
	"tools.xdoubleu.com/platform/api/config"
)

type releaseBody struct {
	Tag        string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func newRelease(
	tag string, draft, prerelease bool, assets map[string]string,
) releaseBody {
	out := releaseBody{Tag: tag, Draft: draft, Prerelease: prerelease, Assets: nil}
	for name, url := range assets {
		out.Assets = append(out.Assets, struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		}{Name: name, URL: url})
	}
	return out
}

func TestOpenLatestReleaseAsset(t *testing.T) {
	var calls atomic.Int32
	var fail atomic.Bool
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/download/appcast.xml":
				_, _ = io.WriteString(w, "<rss/>")
			case "/repos/xdoubleu/tools.xdoubleu.com/releases":
				calls.Add(1)
				if fail.Load() {
					http.Error(w, "down", http.StatusBadGateway)
					return
				}
				assert.Equal(t, "tools.xdoubleu.com reading-library bot",
					r.Header.Get("User-Agent"))
				releases := []releaseBody{
					newRelease("kobo-gateway-draft", true, false, map[string]string{
						"appcast.xml": server.URL + "/download/appcast.xml",
					}),
					newRelease("kobo-gateway-new", false, false, map[string]string{
						"appcast.xml": server.URL + "/download/appcast.xml",
					}),
					newRelease("other-app-1", false, false, map[string]string{
						"appcast.xml": server.URL + "/download/other",
					}),
					newRelease("kobo-gateway-prerelease", false, true, map[string]string{
						"appcast.xml": server.URL + "/download/pre",
					}),
				}
				_ = json.NewEncoder(w).Encode(releases)
			default:
				http.NotFound(w, r)
			}
		}))
	defer server.Close()

	now := time.Unix(1000, 0)
	client := githubrelease.NewWith(githubrelease.Options{
		BaseURL: server.URL, Env: config.TestEnv, TTL: time.Minute,
		Now: func() time.Time { return now }, AllowInsecureAssetHost: true,
	})
	body, _, err := client.Open(t.Context(), "appcast.xml")
	require.NoError(t, err)
	raw, err := io.ReadAll(body)
	require.NoError(t, err)
	require.NoError(t, body.Close())
	assert.Equal(t, "<rss/>", string(raw))

	// Within the TTL the release list is reused.
	_, _, err = client.Open(t.Context(), "appcast.xml")
	require.NoError(t, err)
	assert.Equal(t, int32(1), calls.Load())

	// A missing asset in a known release is not found.
	_, _, err = client.Open(t.Context(), "KoboGateway-99.zip")
	assert.ErrorIs(t, err, domain.ErrUpdateAssetNotFound)

	// After the TTL a failed refresh falls back to the cached list.
	now = now.Add(2 * time.Minute)
	fail.Store(true)
	body, _, err = client.Open(t.Context(), "appcast.xml")
	require.NoError(t, err)
	require.NoError(t, body.Close())
}

func TestOpenFailsWithoutCacheAndRejectsBadURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "down", http.StatusInternalServerError)
		},
	))
	server.Close()
	client := githubrelease.NewWith(githubrelease.Options{
		BaseURL: server.URL, Env: config.TestEnv, TTL: 0, Now: nil,
		AllowInsecureAssetHost: false,
	})
	_, _, err := client.Open(context.Background(), "kobo-gateway.dmg")
	assert.Error(t, err)
}

func TestOpenRefusesNonGitHubAssetAddress(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode([]releaseBody{
				newRelease("kobo-gateway-1", false, false, map[string]string{
					"kobo-gateway.dmg": "https://example.com/kobo-gateway.dmg",
				}),
			})
		},
	))
	defer server.Close()
	client := githubrelease.NewWith(githubrelease.Options{
		BaseURL: server.URL, Env: config.TestEnv, TTL: 0, Now: nil,
		AllowInsecureAssetHost: false,
	})
	_, _, err := client.Open(t.Context(), "kobo-gateway.dmg")
	assert.Error(t, err)
}

func TestOpenFailsOnAssetHTTPError(t *testing.T) {
	assets := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "missing", http.StatusNotFound)
		},
	))
	defer assets.Close()
	api := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode([]releaseBody{
				newRelease("kobo-gateway-1", false, false, map[string]string{
					"kobo-gateway.dmg": assets.URL + "/missing",
				}),
			})
		},
	))
	defer api.Close()
	client := githubrelease.NewWith(githubrelease.Options{
		BaseURL: api.URL, Env: config.TestEnv, TTL: 0, Now: nil,
		AllowInsecureAssetHost: true,
	})
	_, _, err := client.Open(t.Context(), "kobo-gateway.dmg")
	assert.Error(t, err)
}
