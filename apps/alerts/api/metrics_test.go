package alerts_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/alerts/api/internal/alertstest"
)

func TestMetricsHandlerExposesIssueSignalMetrics(t *testing.T) {
	env := alertstest.Env()
	env["OBSERVABILITY_INGEST_SECRET"] = "scrape-secret"
	app := alertstest.New(testDB, env, nil)

	unauthorized := httptest.NewRecorder()
	app.MetricsHandler().ServeHTTP(
		unauthorized, httptest.NewRequest(http.MethodGet, "/metrics", nil),
	)
	assert.Equal(t, http.StatusUnauthorized, unauthorized.Code)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("Authorization", "Bearer scrape-secret")
	app.MetricsHandler().ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "github_security_alerts_fetch_ok")
	assert.Contains(t, body, "sentry_unresolved_issues_fetch_ok")
	assert.Contains(t, body, "go_goroutines")
}
