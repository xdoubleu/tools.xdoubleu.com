package alerts_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	alerts "tools.xdoubleu.com/apps/alerts/api"
	"tools.xdoubleu.com/apps/alerts/api/internal/alertstest"
)

func TestTodosHooksCRUDNeverReturnTheToken(t *testing.T) {
	w := newWorld(t)
	hook := w.createHook(" Board ", "https://todos.example/hooks/abc ", "secret-token")
	assert.Equal(t, "Board", hook.Name)
	assert.Equal(t, "https://todos.example/hooks/abc", hook.URL)
	assert.NotEmpty(t, hook.ID)

	status, resp := w.send(http.MethodGet, "/alerts/todos-hooks", "")
	require.Equal(t, http.StatusOK, status, resp)
	assert.NotContains(t, resp, "secret-token")
	hooks := decode[[]alerts.TodoHook](t, resp)
	require.Len(t, hooks, 1)
	assert.Equal(t, hook, hooks[0])

	// The stored token is sealed, not plaintext.
	var sealed []byte
	require.NoError(t, testDB.QueryRow(context.Background(),
		"SELECT token_sealed FROM alerts.todos_hooks WHERE id::text = $1", hook.ID,
	).Scan(&sealed))
	assert.NotContains(t, string(sealed), "secret-token")
	assert.NotEqual(t, []byte("secret-token"), sealed)

	// Updating without a token keeps the stored bytes.
	body, err := json.Marshal(map[string]string{
		"name": "Renamed", "url": "https://todos.example/hooks/def",
	})
	require.NoError(t, err)
	status, resp = w.send(http.MethodPut, "/alerts/todos-hooks/"+hook.ID, string(body))
	require.Equal(t, http.StatusOK, status, resp)
	assert.NotContains(t, resp, "token")
	updated := decode[alerts.TodoHook](t, resp)
	assert.Equal(t, "Renamed", updated.Name)
	assert.Equal(t, "https://todos.example/hooks/def", updated.URL)
	var kept []byte
	require.NoError(t, testDB.QueryRow(context.Background(),
		"SELECT token_sealed FROM alerts.todos_hooks WHERE id::text = $1", hook.ID,
	).Scan(&kept))
	assert.Equal(t, sealed, kept)

	// A non-empty token replaces it.
	body, err = json.Marshal(map[string]string{
		"name": "Renamed", "url": "https://todos.example/hooks/def",
		"token": "new-token",
	})
	require.NoError(t, err)
	status, resp = w.send(http.MethodPut, "/alerts/todos-hooks/"+hook.ID, string(body))
	require.Equal(t, http.StatusOK, status, resp)
	var replaced []byte
	require.NoError(t, testDB.QueryRow(context.Background(),
		"SELECT token_sealed FROM alerts.todos_hooks WHERE id::text = $1", hook.ID,
	).Scan(&replaced))
	assert.NotEqual(t, sealed, replaced)

	status, _ = w.send(http.MethodDelete, "/alerts/todos-hooks/"+hook.ID, "")
	assert.Equal(t, http.StatusNoContent, status)
	status, _ = w.send(http.MethodDelete, "/alerts/todos-hooks/"+hook.ID, "")
	assert.Equal(t, http.StatusNotFound, status)
}

func TestTodosHookValidation(t *testing.T) {
	w := newWorld(t)
	hook := w.createHook("ok", "http://todos.example/hooks/ok", "t")
	for name, body := range map[string]map[string]string{
		"no name": {"url": "https://todos.example/h", "token": "t"},
		"long name": {
			"name": strings.Repeat("x", 101),
			"url":  "https://todos.example/h", "token": "t",
		},
		"no token":    {"name": "h", "url": "https://todos.example/h"},
		"blank token": {"name": "h", "url": "https://todos.example/h", "token": " "},
		"bad scheme":  {"name": "h", "url": "ftp://todos.example/h", "token": "t"},
		"no host":     {"name": "h", "url": "https://", "token": "t"},
		"bad url":     {"name": "h", "url": "://", "token": "t"},
		"long url": {
			"name": "h", "url": "https://x/" + strings.Repeat("a", 3000),
			"token": "t",
		},
		"long token": {"name": "h", "url": "https://x/", "token": strings.Repeat("t", 5000)},
	} {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		status, resp := w.send(http.MethodPost, "/alerts/todos-hooks", string(raw))
		assert.Equal(t, http.StatusUnprocessableEntity, status, name+" "+resp)
	}
	// Update may omit the token, but an existing hook still needs a valid URL and name.
	body := `{"name":"ok","url":"ftp://bad"}`
	status, _ := w.send(http.MethodPut, "/alerts/todos-hooks/"+hook.ID, body)
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	status, _ = w.send(http.MethodPut,
		"/alerts/todos-hooks/"+uuid.NewString(),
		`{"name":"ok","url":"https://x/"}`)
	assert.Equal(t, http.StatusNotFound, status)
}

func TestRulesCRUDAndValidation(t *testing.T) {
	w := newWorld(t)
	hook := w.createHook("Board", "https://todos.example/hooks/abc", "token")
	status, resp := w.send(http.MethodGet, "/alerts/rules", "")
	require.Equal(t, http.StatusOK, status, resp)
	assert.Equal(t, "[]", strings.TrimSpace(resp))

	id := uuid.NewString()
	fields := map[string]any{
		"id": id, "name": " High CPU ", "enabled": true,
		"matchSource": " prometheus ", "matchRule": "HighCPU",
		"matchSeverity": "critical", "destination": "board",
		"todosHookId": hook.ID, "section": " Ops ",
		"labels": []string{" ops ", "infra"}, "priority": 3,
	}
	rule := w.createRule(fields)
	assert.Equal(t, id, rule.ID)
	assert.Equal(t, "High CPU", rule.Name)
	assert.Equal(t, "prometheus", rule.MatchSource)
	assert.Equal(t, "HighCPU", rule.MatchRule)
	assert.Equal(t, "critical", rule.MatchSeverity)
	assert.Equal(t, "board", rule.Destination)
	assert.Equal(t, hook.ID, rule.TodosHookID)
	assert.Equal(t, "Ops", rule.Section)
	assert.Equal(t, []string{"ops", "infra"}, rule.Labels)
	assert.Equal(t, 3, rule.Priority)
	assert.False(t, rule.CreatedAt.IsZero())
	assert.False(t, rule.UpdatedAt.IsZero())

	// Creating the same id again is idempotent.
	again := w.createRule(fields)
	assert.Equal(t, rule.ID, again.ID)
	assert.Equal(t, rule.Name, again.Name)

	status, resp = w.send(http.MethodGet, "/alerts/rules", "")
	require.Equal(t, http.StatusOK, status, resp)
	assert.Len(t, decode[[]alerts.Rule](t, resp), 1)

	changed := map[string]any{
		"name": "Low CPU", "enabled": false,
		"matchSource": "prometheus", "matchRule": "LowCPU",
		"matchSeverity": "warning", "destination": "slack",
		"section": "Other", "labels": []string{}, "priority": 1,
	}
	body, err := json.Marshal(changed)
	require.NoError(t, err)
	status, resp = w.send(http.MethodPut, "/alerts/rules/"+id, string(body))
	require.Equal(t, http.StatusOK, status, resp)
	updated := decode[alerts.Rule](t, resp)
	assert.Equal(t, "Low CPU", updated.Name)
	assert.False(t, updated.Enabled)
	assert.Equal(t, "slack", updated.Destination)
	assert.Empty(t, updated.TodosHookID)
	assert.Empty(t, updated.Labels)
	assert.Equal(t, 1, updated.Priority)
	assert.True(t, !updated.UpdatedAt.Before(rule.UpdatedAt))

	status, _ = w.send(http.MethodPut, "/alerts/rules/"+uuid.NewString(), string(body))
	assert.Equal(t, http.StatusNotFound, status)

	status, _ = w.send(http.MethodDelete, "/alerts/rules/"+id, "")
	assert.Equal(t, http.StatusNoContent, status)
	status, _ = w.send(http.MethodDelete, "/alerts/rules/"+id, "")
	assert.Equal(t, http.StatusNotFound, status)
}

func TestRuleValidation(t *testing.T) {
	w := newWorld(t)
	hook := w.createHook("Board", "https://todos.example/hooks/abc", "token")
	valid := func() map[string]any {
		return map[string]any{
			"name": "Rule", "enabled": true, "destination": "board",
			"todosHookId": hook.ID, "labels": []string{}, "priority": 0,
		}
	}
	for name, mutate := range map[string]func(map[string]any){
		"no name":           func(r map[string]any) { r["name"] = " " },
		"long name":         func(r map[string]any) { r["name"] = strings.Repeat("x", 101) },
		"bad destination":   func(r map[string]any) { r["destination"] = "email" },
		"no destination":    func(r map[string]any) { r["destination"] = "" },
		"no hook for board": func(r map[string]any) { delete(r, "todosHookId") },
		"bad hook id":       func(r map[string]any) { r["todosHookId"] = "not-a-uuid" },
		"known no hook":     func(r map[string]any) { r["todosHookId"] = uuid.NewString() },
		"no hook for both": func(r map[string]any) {
			r["destination"] = "both"
			delete(r, "todosHookId")
		},
		"priority low":  func(r map[string]any) { r["priority"] = -1 },
		"priority high": func(r map[string]any) { r["priority"] = 5 },
		"blank label":   func(r map[string]any) { r["labels"] = []string{" "} },
		"duplicate label": func(r map[string]any) {
			r["labels"] = []string{"a", " a "}
		},
		"long label": func(r map[string]any) {
			r["labels"] = []string{strings.Repeat("l", 101)}
		},
		"too many labels": func(r map[string]any) {
			labels := make([]string, 51)
			for i := range labels {
				labels[i] = strings.Repeat("l", 1) + string(rune('a'+i%26)) + uuid.NewString()
			}
			r["labels"] = labels
		},
		"long matchSource": func(r map[string]any) {
			r["matchSource"] = strings.Repeat("x", 201)
		},
		"long matchRule": func(r map[string]any) {
			r["matchRule"] = strings.Repeat("x", 201)
		},
		"long matchSeverity": func(r map[string]any) {
			r["matchSeverity"] = strings.Repeat("x", 201)
		},
	} {
		body := valid()
		mutate(body)
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		status, resp := w.send(http.MethodPost, "/alerts/rules", string(raw))
		assert.Equal(t, http.StatusUnprocessableEntity, status, name+" "+resp)
	}

	// Slack rules need no hook; "both" needs one.
	for _, destination := range []string{"slack", "both"} {
		body := valid()
		body["destination"] = destination
		if destination == "slack" {
			delete(body, "todosHookId")
		}
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		status, resp := w.send(http.MethodPost, "/alerts/rules", string(raw))
		assert.Equal(t, http.StatusCreated, status, destination+" "+resp)
	}

	// Deleting the hook clears the rule's reference.
	status, _ := w.send(http.MethodDelete, "/alerts/todos-hooks/"+hook.ID, "")
	require.Equal(t, http.StatusNoContent, status)
	status, resp := w.send(http.MethodGet, "/alerts/rules", "")
	require.Equal(t, http.StatusOK, status, resp)
	for _, rule := range decode[[]alerts.Rule](t, resp) {
		assert.Empty(t, rule.TodosHookID)
	}
}

func TestSettingsSealTheSlackWebhook(t *testing.T) {
	w := newWorld(t)
	status, resp := w.send(http.MethodGet, "/alerts/settings", "")
	require.Equal(t, http.StatusOK, status, resp)
	assert.JSONEq(t, `{"slackConfigured":false}`, resp)

	const webhook = "https://hooks.slack.com/services/T/B/X"
	w.setSlack(webhook)
	status, resp = w.send(http.MethodGet, "/alerts/settings", "")
	require.Equal(t, http.StatusOK, status, resp)
	assert.JSONEq(t, `{"slackConfigured":true}`, resp)
	assert.NotContains(t, resp, webhook)

	var sealed []byte
	require.NoError(t, testDB.QueryRow(context.Background(),
		"SELECT slack_webhook_sealed FROM alerts.settings WHERE id = true",
	).Scan(&sealed))
	assert.NotEmpty(t, sealed)
	assert.NotContains(t, string(sealed), "hooks.slack.com")

	for _, bad := range []string{
		"http://hooks.slack.com/services/T/B/X", "not a url", "https://",
		"https://x/" + strings.Repeat("a", 3000),
	} {
		body, err := json.Marshal(map[string]string{"slackWebhookUrl": bad})
		require.NoError(t, err)
		status, resp = w.send(http.MethodPut, "/alerts/settings", string(body))
		assert.Equal(t, http.StatusUnprocessableEntity, status, bad+" "+resp)
	}

	w.setSlack("")
	status, resp = w.send(http.MethodGet, "/alerts/settings", "")
	require.Equal(t, http.StatusOK, status, resp)
	assert.JSONEq(t, `{"slackConfigured":false}`, resp)
}

func TestDeliveriesAreListedNewestFirstWithLimit(t *testing.T) {
	w := newWorld(t)
	for i, at := range []string{
		"2026-12-30T10:00:00Z", "2026-12-30T12:00:00Z", "2026-12-30T11:00:00Z",
	} {
		_, err := testDB.Exec(context.Background(), `
			INSERT INTO alerts.deliveries (
				received_at, source, rule, fingerprint, severity, summary,
				source_url, labels, destination, status, error, result
			) VALUES ($1, 'prometheus', $2, 'fp', 'critical', 'sum', 'https://x',
				'{"host":"a"}', 'board', 'sent', '', 'todos task #1 (created)')`,
			at, "rule-"+string(rune('a'+i)))
		require.NoError(t, err)
	}
	status, resp := w.send(http.MethodGet, "/alerts/deliveries", "")
	require.Equal(t, http.StatusOK, status, resp)
	all := decode[[]alerts.Delivery](t, resp)
	require.Len(t, all, 3)
	assert.Equal(t, "rule-b", all[0].Rule)
	assert.Equal(t, "rule-c", all[1].Rule)
	assert.Equal(t, "rule-a", all[2].Rule)
	assert.Equal(t, map[string]string{"host": "a"}, all[0].Labels)
	_, err := parseTime(all[0].ReceivedAt)
	assert.NoError(t, err)

	status, resp = w.send(http.MethodGet, "/alerts/deliveries?limit=2", "")
	require.Equal(t, http.StatusOK, status, resp)
	assert.Len(t, decode[[]alerts.Delivery](t, resp), 2)

	for _, limit := range []string{"0", "501", "x"} {
		status, _ = w.send(http.MethodGet, "/alerts/deliveries?limit="+limit, "")
		assert.Equal(t, http.StatusUnprocessableEntity, status, limit)
	}
}

func TestOwnedAPIIsBehindTheGate(t *testing.T) {
	w := newWorld(t)
	r := httptestRequest(http.MethodGet, "/alerts/rules", "", nil)
	status, _ := w.serve(r)
	assert.Equal(t, http.StatusUnauthorized, status)

	r = httptestRequest(http.MethodGet, "/alerts/rules", "", map[string]string{
		"X-User-Id": alertstest.UserID, "X-User-Groups": "other",
	})
	status, _ = w.serve(r)
	assert.Equal(t, http.StatusForbidden, status)

	r = httptestRequest(http.MethodGet, "/alerts/rules", "", map[string]string{
		"X-User-Id": alertstest.UserID, "X-User-Groups": "alerts",
	})
	status, _ = w.serve(r)
	assert.Equal(t, http.StatusOK, status)

	// Ingest is public to the gate: it answers its own auth, not 401/403.
	r = httptestRequest(http.MethodPost, "/alerts/ingest/alertmanager", "{}", nil)
	status, _ = w.serve(r)
	assert.Equal(t, http.StatusUnauthorized, status)
}
