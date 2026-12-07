package local_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/local"
)

const rulesJSON = `{"status":"success","data":{"groups":[{"rules":[
 {"name":"High CPU","alerts":[
  {"labels":{"alertname":"High CPU","instance":"db1","grafana_folder":"x"},
   "state":"Alerting","activeAt":"2026-12-07T10:00:00Z"},
  {"labels":{"instance":"db2"},"state":"Pending","activeAt":"2026-12-07T11:00:00Z"},
  {"labels":{"instance":"db3"},"state":"Normal","activeAt":"2026-12-07T09:00:00Z"}]},
 {"name":"Disk","alerts":[{"labels":{},"state":"Firing"}]}]}]}}`

func grafanaServer(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		assert.Equal(t, "/api/prometheus/grafana/api/v1/rules", r.URL.Path)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
	ts := httptest.NewServer(http.HandlerFunc(handler))
	t.Cleanup(ts.Close)
	return ts
}

func configured(t *testing.T, ts *httptest.Server, token string) *local.Grafana {
	t.Helper()
	g := local.NewGrafana(memSecrets{}, ts.Client())
	require.NoError(t, g.Save(ts.URL+"/", token))
	return g
}

func TestGrafanaListsFiringAndPendingAlerts(t *testing.T) {
	ts := grafanaServer(t, http.StatusOK, rulesJSON)
	g := configured(t, ts, "tok")
	assert.True(t, g.Enabled())

	issues, err := g.Issues(t.Context())
	require.NoError(t, err)
	require.Len(t, issues, 3)
	assert.Equal(t, "Disk", issues[0].Title, "no activeAt is newest")
	assert.Equal(t, "High CPU (instance=db2)", issues[1].Title)
	assert.Equal(t, local.SeverityWarning, issues[1].Severity)
	assert.Equal(t, "High CPU (instance=db1)", issues[2].Title)
	assert.Equal(t, local.SeverityError, issues[2].Severity)
	assert.Equal(t, ts.URL+"/alerting/list", issues[2].Link)
	assert.Equal(t, time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC), issues[2].Since.UTC())
}

func TestGrafanaBadTokenIsAClearError(t *testing.T) {
	ts := grafanaServer(t, http.StatusOK, rulesJSON)
	_, err := configured(t, ts, "wrong").Issues(t.Context())
	require.ErrorContains(t, err, "rejected the token")
	assert.NotContains(t, err.Error(), "wrong")
}

func TestGrafanaOtherFailures(t *testing.T) {
	_, err := configured(t, grafanaServer(t, http.StatusBadGateway, ""), "tok").
		Issues(t.Context())
	require.ErrorContains(t, err, "HTTP 502")

	_, err = configured(t, grafanaServer(t, http.StatusOK, "<html>"), "tok").
		Issues(t.Context())
	require.ErrorContains(t, err, "not Grafana's rules list")

	ts := grafanaServer(t, http.StatusOK, "{}")
	g := configured(t, ts, "tok")
	ts.Close()
	_, err = g.Issues(t.Context())
	require.ErrorContains(t, err, "reach Grafana")
}

func TestGrafanaUnsetIsLeftOffThePage(t *testing.T) {
	g := local.NewGrafana(memSecrets{}, nil)
	assert.False(t, g.Enabled())
	_, err := g.Issues(t.Context())
	require.Error(t, err)

	e := newMonitorEnv(t)
	rep, err := e.monitor(g).Report(t.Context())
	require.NoError(t, err)
	assert.Len(t, rep.Sections, 1, "only the factory section")
}

func TestGrafanaRefusesNonPublicAddresses(t *testing.T) {
	ts := grafanaServer(t, http.StatusOK, rulesJSON)
	g := local.NewGrafana(memSecrets{}, nil)
	require.NoError(t, g.Save(ts.URL, "tok"))
	_, err := g.Issues(t.Context())
	require.ErrorContains(t, err, "non-public address blocked")
}

func TestGrafanaSaveValidates(t *testing.T) {
	g := local.NewGrafana(memSecrets{}, nil)
	require.Error(t, g.Save("ftp://x", "tok"))
	require.Error(t, g.Save("not a url", "tok"))
	require.Error(t, g.Save("https://g.example.com", " "))
	require.NoError(t, g.Save(" https://u:p@g.example.com/sub/?q=1#f ", " tok "))
	want := local.GrafanaStatus{Configured: true, URL: "https://g.example.com/sub"}
	assert.Equal(t, want, g.Status())
	require.NoError(t, g.Remove())
	assert.False(t, g.Status().Configured)
}

func TestGrafanaSettingsAPI(t *testing.T) {
	secrets := memSecrets{}
	g := local.NewGrafana(secrets, nil)
	h := local.WithGrafana(g, slog.New(slog.DiscardHandler), http.NotFoundHandler())
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)

	do := func(method, body string, browser bool) (int, string) {
		req, err := http.NewRequestWithContext(t.Context(), method,
			ts.URL+"/local/grafana", strings.NewReader(body))
		require.NoError(t, err)
		if browser {
			req.Header.Set("Sec-Fetch-Site", "same-origin")
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}

	code, _ := do(http.MethodPut, `{"url":"https://g.example.com","token":"t"}`, false)
	assert.Equal(t, http.StatusForbidden, code)
	assert.Empty(t, secrets)

	code, body := do(http.MethodPut, `{"url":"nope","token":"t"}`, true)
	assert.Equal(t, http.StatusBadRequest, code)
	assert.Contains(t, body, "http(s) URL")

	code, _ = do(http.MethodPut, `{`, true)
	assert.Equal(t, http.StatusBadRequest, code)

	code, body = do(http.MethodPut,
		`{"url":"https://g.example.com","token":"s3cret"}`, true)
	assert.Equal(t, http.StatusOK, code)
	assert.Contains(t, body, `"configured":true`)
	assert.NotContains(t, body, "s3cret")

	code, body = do(http.MethodGet, "", false)
	assert.Equal(t, http.StatusOK, code)
	assert.Contains(t, body, "g.example.com")

	code, body = do(http.MethodDelete, "", true)
	assert.Equal(t, http.StatusOK, code)
	assert.Contains(t, body, `"configured":false`)
}
