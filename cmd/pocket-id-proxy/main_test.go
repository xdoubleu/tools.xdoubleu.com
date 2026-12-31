package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestReadConfig(t *testing.T) {
	cfg, err := readConfig(env(map[string]string{
		"POCKET_ID_ADDRESS":       "pocket-id:1411",
		"POCKET_ID_URL":           "https://id.example.com/",
		"POCKET_ID_CLIENT_SECRET": "secret",
	}))
	require.NoError(t, err)
	assert.Equal(t, "http://pocket-id:1411", cfg.address)
	assert.Equal(t, "https://id.example.com/api", cfg.resource)
	assert.Equal(t, "gateway-api", cfg.clientID, "the client ID has a default")
	assert.Equal(t, "secret", cfg.clientSecret)
	assert.Equal(t, defaultPort, cfg.port)
	assert.Equal(t, "pocket-id:1411", cfg.upstream.Host)

	cfg, err = readConfig(env(map[string]string{
		"POCKET_ID_ADDRESS":       "http://pocket-id:1411/",
		"POCKET_ID_URL":           "http://id.test",
		"POCKET_ID_CLIENT_ID":     "other-api",
		"POCKET_ID_CLIENT_SECRET": "secret",
		"PORT":                    "9000",
	}))
	require.NoError(t, err)
	assert.Equal(t, "http://pocket-id:1411", cfg.address)
	assert.Equal(t, "other-api", cfg.clientID)
	assert.Equal(t, "9000", cfg.port)
}

func TestReadConfigRefusesMissingValues(t *testing.T) {
	for _, missing := range []string{
		"POCKET_ID_ADDRESS", "POCKET_ID_URL", "POCKET_ID_CLIENT_SECRET",
	} {
		values := map[string]string{
			"POCKET_ID_ADDRESS":       "http://pocket-id:1411",
			"POCKET_ID_URL":           "http://id.test",
			"POCKET_ID_CLIENT_SECRET": "secret",
		}
		delete(values, missing)
		_, err := readConfig(env(values))
		require.ErrorContains(t, err, missing)
	}
	_, err := readConfig(env(map[string]string{
		"POCKET_ID_ADDRESS":       "http://",
		"POCKET_ID_URL":           "http://id.test",
		"POCKET_ID_CLIENT_SECRET": "secret",
	}))
	require.ErrorContains(t, err, "POCKET_ID_ADDRESS")
}

func TestServerAnswersHealth(t *testing.T) {
	server := newServer(config{
		address:  "http://pocket-id:1411",
		resource: "http://id.test/api",
		clientID: "gateway-api", clientSecret: "secret",
		port: "0", upstream: mustURL(t, "http://pocket-id:1411"),
	})
	rec := httptest.NewRecorder()
	server.Handler.ServeHTTP(rec,
		httptest.NewRequest(http.MethodGet, "http://proxy/healthz", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "ok", rec.Body.String())
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	require.NoError(t, err)
	return parsed
}

func TestRunRefusesMissingConfig(t *testing.T) {
	err := run(env(map[string]string{}))
	require.ErrorContains(t, err, "POCKET_ID_ADDRESS")
}

func TestServeStopsWhenContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := serve(ctx, config{
		address:  "http://pocket-id:1411",
		resource: "http://id.test/api",
		clientID: "gateway-api", clientSecret: "secret",
		port: "0", upstream: mustURL(t, "http://pocket-id:1411"),
	})
	require.NoError(t, err)
}

func TestServeReturnsListenError(t *testing.T) {
	err := serve(t.Context(), config{
		address:  "http://pocket-id:1411",
		resource: "http://id.test/api",
		clientID: "gateway-api", clientSecret: "secret",
		port: "not-a-port", upstream: mustURL(t, "http://pocket-id:1411"),
	})
	require.Error(t, err)
}
