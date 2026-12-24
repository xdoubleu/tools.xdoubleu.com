package githubapp_test

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/factory/api/outbound/githubapp"
)

func serveFindings(t *testing.T, f *fakeGitHub, alertStatus int) {
	reply := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			if alertStatus != 0 {
				w.WriteHeader(alertStatus)
				return
			}
			_, _ = io.WriteString(w, body)
		}
	}
	f.mux.HandleFunc("GET /repos/{o}/{r}/actions/runs",
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "main", r.URL.Query().Get("branch"))
			_, _ = io.WriteString(w, `{"workflow_runs":[
				{"workflow_id":1,"name":"CI","conclusion":"failure","html_url":"run1",
					"updated_at":"2026-12-01T10:00:00Z"},
				{"workflow_id":1,"name":"CI","conclusion":"success","html_url":"old"},
				{"workflow_id":2,"name":"Deploy","conclusion":"success","html_url":"ok"}]}`)
		})
	f.mux.HandleFunc("GET /repos/{o}/{r}/pulls",
		func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `[
				{"html_url":"pr1","number":1,"title":"Red","head":{"sha":"aaa"}},
				{"html_url":"pr2","number":2,"title":"Green","head":{"sha":"bbb"}}]`)
		})
	f.mux.HandleFunc("GET /repos/{o}/{r}/commits/{sha}/check-runs",
		func(w http.ResponseWriter, r *http.Request) {
			conclusion := "success"
			if r.PathValue("sha") == "aaa" {
				conclusion = "failure"
			}
			_, _ = io.WriteString(w, `{"total_count":1,"check_runs":[
				{"name":"ci-pass","status":"completed","conclusion":"`+conclusion+`"}]}`)
		})
	f.mux.HandleFunc("GET /repos/{o}/{r}/dependabot/alerts", reply(`[
		{"html_url":"dep1","created_at":"2026-12-02T10:00:00Z",
			"security_advisory":{"summary":"Bad","severity":"high"},
			"dependency":{"package":{"name":"lodash"}}}]`))
	f.mux.HandleFunc("GET /repos/{o}/{r}/code-scanning/alerts", reply(`[
		{"html_url":"cs1","rule":{"description":"XSS","security_severity_level":"medium"}}]`))
	f.mux.HandleFunc("GET /repos/{o}/{r}/secret-scanning/alerts", reply(`[
		{"html_url":"ss1","secret_type_display_name":"AWS key"}]`))
}

func TestFindingsCoverRedRunsFailingPullsAndAlerts(t *testing.T) {
	key, pkcs1, _ := newKey(t)
	f := newFake(t, key)
	serveFindings(t, f, 0)
	c := newClient(t, f, pkcs1)

	got, err := c.Findings(t.Context(), "acme", "widgets", "main")

	require.NoError(t, err)
	byURL := map[string]githubapp.Finding{}
	for _, g := range got {
		byURL[g.URL] = g
	}
	assert.Len(t, got, 5)
	assert.Equal(t, githubapp.KindWorkflow, byURL["run1"].Kind)
	assert.Equal(t, "CI is red on main", byURL["run1"].Title)
	assert.Equal(t, githubapp.KindPullCI, byURL["pr1"].Kind)
	assert.Equal(t, githubapp.SeverityCritical, byURL["dep1"].Severity)
	assert.Equal(t, githubapp.SeverityWarning, byURL["cs1"].Severity)
	assert.Equal(t, githubapp.SeverityCritical, byURL["ss1"].Severity)
	assert.Equal(t, "Dependabot high: Bad (lodash)", byURL["dep1"].Title)
}

func TestAnAlertFeatureThatIsOffCountsAsNone(t *testing.T) {
	key, pkcs1, _ := newKey(t)
	f := newFake(t, key)
	serveFindings(t, f, http.StatusNotFound)
	c := newClient(t, f, pkcs1)

	got, err := c.Findings(t.Context(), "acme", "widgets", "main")

	require.NoError(t, err)
	assert.Len(t, got, 2)
}

func TestAnAlertServerErrorIsReportedBesideWhatWasRead(t *testing.T) {
	key, pkcs1, _ := newKey(t)
	f := newFake(t, key)
	serveFindings(t, f, http.StatusInternalServerError)
	c := newClient(t, f, pkcs1)

	got, err := c.Findings(t.Context(), "acme", "widgets", "main")

	require.ErrorContains(t, err, "dependabot")
	assert.Len(t, got, 2)
}

func TestWithoutTheSecurityPermissionsCIIsStillReadAndTheGapIsNamed(t *testing.T) {
	key, pkcs1, _ := newKey(t)
	f := newFake(t, key)
	serveFindings(t, f, 0)
	f.denySecurity = true
	c := newClient(t, f, pkcs1)

	got, err := c.Findings(t.Context(), "acme", "widgets", "main")

	require.ErrorContains(t, err, "security read permissions")
	assert.Len(t, got, 2)
}

func TestFindingsNeedARepositoryTheAppIsInstalledOn(t *testing.T) {
	key, pkcs1, _ := newKey(t)
	f := newFake(t, key)
	f.installStatus = http.StatusNotFound
	c := newClient(t, f, pkcs1)

	_, err := c.Findings(t.Context(), "acme", "widgets", "main")

	require.ErrorIs(t, err, githubapp.ErrNotInstalled)
}
