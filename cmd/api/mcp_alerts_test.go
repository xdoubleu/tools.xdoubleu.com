package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	obs "tools.xdoubleu.com/internal/platform/obs"
)

const alertRulesJSON = `{"status":"success","data":{"groups":[` +
	`{"name":"host","rules":[{"name":"PostgresDown","state":"inactive",` +
	`"alerts":[]}]}]}}`

func TestPromAlerts_ReturnsRawResponseBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/api/v1/rules", r.URL.Path)
			assert.Equal(t, "alert", r.URL.Query().Get("type"))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(alertRulesJSON))
		},
	))
	t.Cleanup(srv.Close)

	body, err := obs.PromAlerts(context.Background(), srv.URL)
	require.NoError(t, err)
	assert.JSONEq(t, alertRulesJSON, string(body))
}

func TestPromAlerts_RequestErrorPropagates(t *testing.T) {
	_, err := obs.PromAlerts(context.Background(), "http://[::1]:namedport")
	require.Error(t, err)
}

func TestAppsMCPAlerts_AsAdmin(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(alertRulesJSON))
		},
	))
	t.Cleanup(srv.Close)

	originalURL := testApp.config.PrometheusURL
	testApp.config.PrometheusURL = srv.URL
	t.Cleanup(func() { testApp.config.PrometheusURL = originalURL })

	session := appsMCPSession(t, accessToken.Value)
	//nolint:exhaustruct // only Name/Arguments are needed to call the tool
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "get_alerts",
		Arguments: map[string]any{},
	})
	require.NoError(t, err)
	assert.False(t, res.IsError)
	assert.Contains(t, toolMessage(res, nil), `"status":"success"`)
}

func TestAppsMCPAlerts_NonAdmin(t *testing.T) {
	demoteToUser(t)

	session := appsMCPSession(t, accessToken.Value)
	//nolint:exhaustruct // only Name/Arguments are needed to call the tool
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "get_alerts",
		Arguments: map[string]any{},
	})
	assert.Contains(t, toolMessage(res, err), "admin access required")
}

func TestFilterAlertRules_MatchingRuleKeepsWholeGroup(t *testing.T) {
	body := `{"status":"success","data":{"groups":[` +
		`{"name":"host","rules":[{"name":"HostCPUHigh","state":"inactive",` +
		`"alerts":[]}]},` +
		`{"name":"service-health","rules":[{"name":"IssueSentryUnresolved",` +
		`"state":"firing","alerts":[]}]}` +
		`]}}`

	filtered, err := obs.FilterAlertRules([]byte(body), "IssueSentryUnresolved")
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(filtered, &got))
	data, ok := got["data"].(map[string]any)
	require.True(t, ok)
	groups, ok := data["groups"].([]any)
	require.True(t, ok)
	require.Len(t, groups, 1)
	// The surviving group must come back whole, not just its name.
	asJSON, err := json.Marshal(groups[0])
	require.NoError(t, err)
	assert.Contains(t, string(asJSON), `"firing"`)
	assert.Equal(t, "success", got["status"])
}

func TestFilterAlertRules_NoMatchYieldsEmptyGroups(t *testing.T) {
	filtered, err := obs.FilterAlertRules([]byte(alertRulesJSON), "Nope")
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(filtered, &got))
	data, ok := got["data"].(map[string]any)
	require.True(t, ok)
	groups, ok := data["groups"].([]any)
	require.True(t, ok)
	assert.Empty(t, groups)
}

func TestFilterAlertRules_InvalidJSON(t *testing.T) {
	_, err := obs.FilterAlertRules([]byte("not json"), "Nope")
	require.Error(t, err)
}

func TestFilterAlertRules_MalformedGroup(t *testing.T) {
	// An invalid group is an error, not an empty match.
	_, err := obs.FilterAlertRules(
		[]byte(`{"data":{"groups":["{oops"]}}`), "Nope",
	)
	require.Error(t, err)
}

func TestFilterAlertRules_MissingDataEnvelope(t *testing.T) {
	// No data object still yields an empty data.groups.
	filtered, err := obs.FilterAlertRules([]byte(`{"status":"success"}`), "Nope")
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(filtered, &got))
	data, ok := got["data"].(map[string]any)
	require.True(t, ok)
	groups, ok := data["groups"].([]any)
	require.True(t, ok)
	assert.Empty(t, groups)
}

func TestAppsMCPAlerts_RuleNameFilter(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	srv := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter, _ *http.Request,
	) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"success","data":{"groups":[` +
			`{"name":"a","rules":[{"name":"RuleOne","state":"inactive"}]},` +
			`{"name":"b","rules":[{"name":"RuleTwo","state":"alerting"}]}` +
			`]}}`))
	}))
	t.Cleanup(srv.Close)

	originalURL := testApp.config.PrometheusURL
	testApp.config.PrometheusURL = srv.URL
	t.Cleanup(func() { testApp.config.PrometheusURL = originalURL })

	session := appsMCPSession(t, accessToken.Value)
	//nolint:exhaustruct // only Name/Arguments are needed to call the tool
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "get_alerts",
		Arguments: map[string]any{"rule_name": "RuleTwo"},
	})
	require.NoError(t, err)
	assert.False(t, res.IsError)
	msg := toolMessage(res, nil)
	assert.Contains(t, msg, `"name":"b"`)
	assert.Contains(t, msg, "alerting")
	assert.NotContains(t, msg, "RuleOne")
}
