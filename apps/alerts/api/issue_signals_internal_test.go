package alerts

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/github"
	"tools.xdoubleu.com/platform/api/sentryapi"
)

func TestNewIssueSignalCollectorUsesConnectionsTokens(t *testing.T) {
	var mu sync.Mutex
	asked := map[string][]string{}
	note := func(service, auth string) {
		mu.Lock()
		defer mu.Unlock()
		asked[service] = append(asked[service], auth)
	}

	connServer := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "Bearer app-key", r.Header.Get("Authorization"))
			switch r.URL.Path {
			case "/platform/github/token":
				_, _ = w.Write([]byte(`{"token":"gh-token"}`))
			case "/platform/sentry/token":
				_, _ = w.Write([]byte(`{"token":"sentry-token"}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
	t.Cleanup(connServer.Close)

	ghServer := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			note("github", r.Header.Get("Authorization"))
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/repos/o/r/pulls":
				_, _ = w.Write([]byte(`[{"number":1,"title":"Bump","html_url":"https://gh/pr/1",
					"updated_at":"2026-07-01T10:00:00Z","user":{"login":"renovate"},
					"head":{"sha":"sha1"},"labels":[{"name":"dependencies"}]}]`))
			case "/repos/o/r/commits/sha1/check-runs":
				_, _ = w.Write([]byte(`{"check_runs":[{"name":"ci","status":"completed",
					"conclusion":"failure","html_url":"https://gh/checks/1"}]}`))
			case "/repos/o/r/actions/runs":
				_, _ = w.Write([]byte(`{"workflow_runs":[]}`))
			case "/repos/o/r/dependabot/alerts",
				"/repos/o/r/code-scanning/alerts",
				"/repos/o/r/secret-scanning/alerts":
				_, _ = w.Write([]byte(`[]`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
	t.Cleanup(ghServer.Close)

	sentryServer := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			note("sentry", r.Header.Get("Authorization"))
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Path == "/api/0/projects/org/p1/issues/" {
				_, _ = w.Write([]byte(`[{"id":"1","level":"error","project":"p1"}]`))
				return
			}
			_, _ = w.Write([]byte(`[]`))
		}))
	t.Cleanup(sentryServer.Close)

	github.SetBaseURL(ghServer.URL)
	sentryapi.SetBaseURL(sentryServer.URL)
	t.Cleanup(func() {
		github.SetBaseURL("https://api.github.com")
		sentryapi.SetBaseURL("https://sentry.io")
	})

	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	//nolint:exhaustruct //only the issue-signal settings are exercised
	set := Settings{
		connectionsAddress: connServer.URL,
		connectionsKey:     "app-key",
		githubRepo:         "o/r",
		sentryOrg:          "org",
		sentryProjects:     []string{"p1", "p2"},
	}
	collector := newIssueSignalCollector(set, logger)
	require.NoError(t, collector.Run(t.Context(), logger))

	mu.Lock()
	defer mu.Unlock()
	assert.NotEmpty(t, asked["github"])
	assert.NotEmpty(t, asked["sentry"])
	for _, auth := range asked["github"] {
		assert.Equal(t, "Bearer gh-token", auth)
	}
	for _, auth := range asked["sentry"] {
		assert.Equal(t, "Bearer sentry-token", auth)
	}
	assert.NotContains(t, logs.String(), "level=ERROR")
}

func TestReadSettingsReadsIssueSignalScope(t *testing.T) {
	env := map[string]string{
		"ENCRYPTION_KEY":              "MDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDA=",
		"CONNECTIONS_ADDRESS":         "http://connections:8002",
		"CONNECTIONS_KEY":             "the key",
		"ALERTS_GITHUB_REPO":          " o/r ",
		"ALERTS_SENTRY_ORG":           "org",
		"ALERTS_SENTRY_PROJECTS":      "p1, p2 p3",
		"OBSERVABILITY_INGEST_SECRET": "scrape-secret",
	}
	set, err := ReadSettings(func(name string) string { return env[name] })
	require.NoError(t, err)
	assert.Equal(t, "http://connections:8002", set.connectionsAddress)
	assert.Equal(t, "the key", set.connectionsKey)
	assert.Equal(t, "o/r", set.githubRepo)
	assert.Equal(t, "org", set.sentryOrg)
	assert.Equal(t, []string{"p1", "p2", "p3"}, set.sentryProjects)
	assert.Equal(t, "scrape-secret", set.metricsToken)
}
