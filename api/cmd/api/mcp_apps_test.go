package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/kit/logging"
	"tools.xdoubleu.com/internal/platform/github"
	"tools.xdoubleu.com/internal/platform/sentryapi"
)

// appsToolNames lists every tool /apps/mcp registers. Keep in sync with each
// apps/<app>/mcp.go and registerObservabilityMCPTools.
//
//nolint:gochecknoglobals // shared expectations for the apps-MCP tests
var appsToolNames = []string{
	// factory (16)
	"factory_list_repos", "factory_list_tasks", "factory_get_task", "factory_get_job",
	"factory_create_task", "factory_comment_task", "factory_move_task",
	"factory_move_tasks", "factory_update_task", "factory_list_routines",
	"factory_set_routine", "factory_run_routine", "factory_delete_routine",
	"factory_chat_ask", "factory_job_alert", "factory_job_progress", "factory_job_stats",
	// games (5)
	"games_get_steam", "games_get_steam_game", "games_get_steam_distribution",
	"games_get_recently_active_games", "games_get_integrations",
	"games_get_wishlist",
	// books (16)
	"books_get_library", "books_get_books_progress", "books_search_library",
	"books_search_external", "books_get_external_book",
	"books_get_reading_state", "books_get_series",
	"books_list_resync_proposals", "books_get_book_sources",
	"books_get_source_stats", "books_list_books_in_exact_sources",
	"books_find_duplicates", "books_get_book_file", "books_get_kepub_status",
	"books_list_kobo_devices", "books_get_kobo_device_logs",
	"books_list_kobo_store_books",
	// feeds (5)
	"feeds_list_feeds", "feeds_list_items", "feeds_get_item",
	"feeds_list_filter_rules", "feeds_get_filter_rule_suggestions",
	// recipes (5); create_recipe/update_recipe mutate, draft-preserving (adr-0076)
	"recipes_list_recipes", "recipes_get_recipe", "recipes_create_recipe",
	"recipes_update_recipe",
	"recipes_fetch_video",
	// mealplans (3)
	"mealplans_list_plans", "mealplans_get_plan", "mealplans_suggest_recipes",
	// shoppinglist (9)
	"shoppinglist_get_custom_list", "shoppinglist_get_meal_plan_export_items",
	"shoppinglist_get_plan_ingredient_groups", "shoppinglist_list_categories",
	"shoppinglist_list_stores", "shoppinglist_get_store_categories",
	"shoppinglist_list_item_names", "shoppinglist_list_item_categories",
	"shoppinglist_list_ingredient_units",
	// trains (4)
	"trains_search_stations", "trains_search_journeys",
	"trains_get_journey_detail", "trains_get_irail_diagnostic",
	// learningpaths (7); create_path/update_path/record_progress mutate (adr-0076)
	"learningpaths_list_paths", "learningpaths_get_path",
	"learningpaths_get_progress", "learningpaths_get_todoist_status",
	"learningpaths_create_path", "learningpaths_update_path",
	"learningpaths_record_progress",
	// movies (8); add/update/remove_title mutate (adr-0076)
	"movies_search_titles", "movies_list_backlog", "movies_get_title",
	"movies_get_stats", "movies_get_settings",
	"movies_add_title", "movies_update_title", "movies_remove_title",
	// taste (7); add/remove_favourite_show mutate
	"taste_get_stats", "taste_list_events", "taste_get_profile",
	"taste_list_recommendations", "taste_list_backlog_verdicts",
	"taste_list_favourite_shows", "taste_add_favourite_show",
	"taste_remove_favourite_show",
	// todos (7); add_task/complete_task/update_task mutate (adr-0076)
	"todos_list_tasks", "todos_get_task", "todos_list_projects",
	"todos_list_labels", "todos_add_task", "todos_complete_task",
	"todos_update_task",
	// observability (19, admin-gated)
	"get_job_stats", "get_usage_stats", "get_storage_stats", "get_database_stats",
	"get_failing_pull_requests", "get_workflow_runs", "get_workflow_run_logs",
	"get_security_alerts", "dismiss_security_alert",
	"get_sentry_issues", "get_sentry_issue_event", "resolve_sentry_issue",
	"get_logs",
	"get_slow_transactions", "prom_query", "get_grafana_alerts",
	"get_oauth_connections", "get_notification_settings",
	"get_project_issues_by_status",
}

// appsNetworkTools call external providers; skipped to stay hermetic.
//
//nolint:gochecknoglobals // shared expectations for the apps-MCP tests
var appsNetworkTools = map[string]bool{
	"books_search_external":        true,
	"books_get_external_book":      true,
	"books_get_book_sources":       true,
	"taste_add_favourite_show":     true,
	"movies_add_title":             true,
	"get_failing_pull_requests":    true,
	"get_workflow_runs":            true,
	"get_workflow_run_logs":        true,
	"get_security_alerts":          true,
	"get_sentry_issues":            true,
	"get_sentry_issue_event":       true,
	"get_slow_transactions":        true,
	"get_project_issues_by_status": true,
	"prom_query":                   true,
	"get_grafana_alerts":           true,
}

// bearerRoundTripper attaches a Bearer token to every request.
type bearerRoundTripper struct {
	token string
	base  http.RoundTripper
}

func (b bearerRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	if b.token != "" {
		r = r.Clone(r.Context())
		r.Header.Set("Authorization", "Bearer "+b.token)
	}
	return b.base.RoundTrip(r)
}

func appsMCPSession(t *testing.T, token string) *mcp.ClientSession {
	t.Helper()
	return mcpSession(t, connectServer(t).URL+appsMCPPath, token)
}

// mcpSession connects a client to the MCP server at endpoint, without retries.
func mcpSession(t *testing.T, endpoint, token string) *mcp.ClientSession {
	t.Helper()
	return mcpClientSession(t, endpoint, token, nil)
}

// mcpClientSession is mcpSession with the client's options.
func mcpClientSession(
	t *testing.T, endpoint, token string, opts *mcp.ClientOptions,
) *mcp.ClientSession {
	t.Helper()
	transport := &mcp.StreamableClientTransport{
		Endpoint: endpoint,
		HTTPClient: &http.Client{
			Transport: bearerRoundTripper{token: token, base: http.DefaultTransport},
		},
		MaxRetries:           -1,
		DisableStandaloneSSE: true,
		OAuthHandler:         nil,
		MaxEventSize:         0, // 0 = SDK default (16 MiB) per-event cap
	}

	//nolint:exhaustruct // only Name/Version identify the test client
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, opts)
	session, err := client.Connect(context.Background(), transport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// toolMessage returns a tool call's message, whether a protocol error or an
// error result.
func toolMessage(res *mcp.CallToolResult, err error) string {
	if err != nil {
		return err.Error()
	}
	var b strings.Builder
	for _, c := range res.Content {
		if text, ok := c.(*mcp.TextContent); ok {
			b.WriteString(text.Text)
		}
	}
	return b.String()
}

func TestAppsMCPProtectedResourceMetadata(t *testing.T) {
	ts := connectServer(t)

	resp, err := ts.Client().Get(
		ts.URL + "/.well-known/oauth-protected-resource/apps/mcp",
	)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var md struct {
		Resource             string   `json:"resource"`
		AuthorizationServers []string `json:"authorization_servers"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&md))
	assert.Equal(t, testApp.config.APIURL+appsMCPPath, md.Resource)
	require.Len(t, md.AuthorizationServers, 1)
	assert.Equal(t, testApp.config.AuthIssuer, md.AuthorizationServers[0])
}

func TestAppsMCPUnauthenticated(t *testing.T) {
	ts := connectServer(t)

	req, err := http.NewRequestWithContext(
		context.Background(), http.MethodGet, ts.URL+appsMCPPath, nil,
	)
	require.NoError(t, err)
	resp, err := ts.Client().Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("WWW-Authenticate"), "resource_metadata")
}

func TestAppsMCPInvalidToken(t *testing.T) {
	ts := connectServer(t)

	req, err := http.NewRequestWithContext(
		context.Background(), http.MethodGet, ts.URL+appsMCPPath, nil,
	)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer not-a-real-token")
	resp, err := ts.Client().Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

// TestAppsMCPHandlerAllowsNonLoopbackHost: a loopback connection with a
// non-loopback Host must not trip the go-sdk's DNS-rebinding guard.
func TestAppsMCPHandlerAllowsNonLoopbackHost(t *testing.T) {
	ts := httptest.NewServer(testApp.appsMCPHandler())
	t.Cleanup(ts.Close)

	req, err := http.NewRequestWithContext(
		context.Background(), http.MethodPost, ts.URL, strings.NewReader(`{}`),
	)
	require.NoError(t, err)
	req.Host = "tools.xdoubleu.com"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	resp, err := ts.Client().Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	assert.NotEqual(t, http.StatusForbidden, resp.StatusCode)
	assert.NotContains(t, string(body), "invalid Host header")
}

func TestAppsMCPListToolsAsAdmin(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	session := appsMCPSession(t, accessToken.Value)
	res, err := session.ListTools(context.Background(), nil)
	require.NoError(t, err)

	got := make(map[string]bool, len(res.Tools))
	for _, tool := range res.Tools {
		got[tool.Name] = true
	}
	assert.Len(t, res.Tools, len(appsToolNames))
	for _, name := range appsToolNames {
		assert.Truef(t, got[name], "missing tool %s", name)
	}
}

func TestAppsMCPProjectIssuesToolRequiresProjectNumber(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	session := appsMCPSession(t, accessToken.Value)
	res, err := session.ListTools(context.Background(), nil)
	require.NoError(t, err)

	var tool *mcp.Tool
	for _, tl := range res.Tools {
		if tl.Name == "get_project_issues_by_status" {
			tool = tl
			break
		}
	}
	require.NotNil(t, tool, "get_project_issues_by_status not advertised")

	schemaJSON, err := json.Marshal(tool.InputSchema)
	require.NoError(t, err)
	var schema struct {
		Required []string `json:"required"`
	}
	require.NoError(t, json.Unmarshal(schemaJSON, &schema))
	assert.Contains(t, schema.Required, "project_number")
}

func TestAppsMCPProjectIssuesToolRejectsMissingProjectNumber(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	session := appsMCPSession(t, accessToken.Value)
	//nolint:exhaustruct // name + optional arguments are all a call needs
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "get_project_issues_by_status",
		Arguments: map[string]any{"status": "Ready"},
	})
	require.NoError(t, err)
	assert.True(t, res.IsError, "missing project_number must be rejected before the call")
}

// TestAppsMCPReadToolsReturnData: a hermetic subset of tools returns content.
func TestAppsMCPReadToolsReturnData(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	// Unconfigured external clients degrade; DB-backed tools hit the test schema.
	testApp.githubClient = github.New(
		logging.NewNopLogger(), stubTok(""), configNotConnected(),
	)
	testApp.sentryClient = sentryapi.New(
		logging.NewNopLogger(), stubTok(""), configNotConnected(),
	)

	session := appsMCPSession(t, accessToken.Value)
	tools := []string{
		"games_get_recently_active_games", "books_get_library",
		"feeds_list_feeds", "recipes_list_recipes", "mealplans_list_plans",
		"shoppinglist_list_categories",
		"get_job_stats", "get_usage_stats",
		"get_storage_stats", "get_database_stats",
		"get_failing_pull_requests", "get_workflow_runs", "get_security_alerts",
		"get_sentry_issues", "get_logs", "get_slow_transactions",
		"get_oauth_connections", "get_project_issues_by_status",
	}
	// get_project_issues_by_status requires project_number since the field
	// became required; the others take no arguments.
	toolArgs := map[string]any{
		"get_project_issues_by_status": map[string]any{
			"project_number": 8, "status": "Ready",
		},
	}
	for _, name := range tools {
		//nolint:exhaustruct // name + optional arguments are all a call needs
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      name,
			Arguments: toolArgs[name],
		})
		require.NoErrorf(t, err, "tool %s", name)
		assert.Falsef(t, res.IsError, "tool %s returned an error result", name)
		require.Lenf(t, res.Content, 1, "tool %s", name)
		_, ok := res.Content[0].(*mcp.TextContent)
		assert.Truef(t, ok, "tool %s did not return text content", name)
	}
}

// TestAppsMCPCallAllToolsAsAdmin: the access gate never denies an admin.
// Error results for dummy ids are fine.
func TestAppsMCPCallAllToolsAsAdmin(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	uid := uuid.NewString()
	args := map[string]any{
		"games_get_steam_game":    map[string]any{"game_id": 1},
		"books_search_library":    map[string]any{"query": "x"},
		"books_get_reading_state": map[string]any{"book_id": uid},
		"books_get_series":        map[string]any{"name": "Discworld"},
		"books_get_book_file": map[string]any{
			"book_id": uid,
			"format":  "epub",
		},
		"books_get_kepub_status":     map[string]any{"book_id": uid},
		"books_get_kobo_device_logs": map[string]any{"id": uid},
		"books_list_books_in_exact_sources": map[string]any{
			"sources": []string{"unicat"},
		},
		"recipes_get_recipe": map[string]any{"id": uid},
		"mealplans_get_plan": map[string]any{"id": uid},
		"mealplans_suggest_recipes": map[string]any{
			"plan_id":   uid,
			"meal_date": "2026-01-01",
			"meal_slot": "noon",
		},
		"shoppinglist_get_meal_plan_export_items": map[string]any{"plan_id": uid},
		"shoppinglist_get_plan_ingredient_groups": map[string]any{"plan_id": uid},
		"shoppinglist_get_store_categories":       map[string]any{"store_id": uid},
		"learningpaths_get_path":                  map[string]any{"id": uid},
		"learningpaths_get_progress":              map[string]any{"id": uid},
		"learningpaths_get_todoist_status":        map[string]any{"id": uid},
		"movies_search_titles":                    map[string]any{"query": "x"},
		"movies_get_title":                        map[string]any{"id": uid},
		"taste_remove_favourite_show":             map[string]any{"id": uid},
		"movies_update_title":                     map[string]any{"id": uid},
		"movies_remove_title":                     map[string]any{"id": uid},
		"todos_get_task":                          map[string]any{"id": uid},
		"todos_add_task":                          map[string]any{"title": "x"},
		"todos_complete_task":                     map[string]any{"id": uid},
		"todos_update_task":                       map[string]any{"id": uid},
		"learningpaths_update_path": map[string]any{
			"id": uid, "title": "t",
		},
		"learningpaths_record_progress": map[string]any{
			"item_id": uid, "completed": true,
		},
		"resolve_sentry_issue": map[string]any{"issue_id": uid},
		"dismiss_security_alert": map[string]any{
			"alert_type":   "dependabot",
			"alert_number": 1,
			"reason":       "not_used",
		},
	}

	session := appsMCPSession(t, accessToken.Value)
	for _, name := range appsToolNames {
		if appsNetworkTools[name] {
			continue
		}
		//nolint:exhaustruct // name + optional arguments are all a call needs
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      name,
			Arguments: args[name],
		})
		assert.NotContainsf(t, strings.ToLower(toolMessage(res, err)),
			"access to", "admin was denied tool %s", name)
	}
}

// TestAppsMCPAccessGate: a user granted only "games" is denied other apps'
// tools.
func TestAppsMCPAccessGate(t *testing.T) {
	ctx := context.Background()
	require.NoError(t,
		testApp.appUsersRepo.Upsert(ctx, testUserID, "user@example.com"))
	demoteToUser(t)
	grantAppAccess(t, testUserID, "games")
	t.Cleanup(func() { revokeAppAccess(t, testUserID, "games") })

	session := appsMCPSession(t, accessToken.Value)

	//nolint:exhaustruct // only the tool name is required to call it
	allowed, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "games_get_recently_active_games",
	})
	require.NoError(t, err)
	assert.False(t, allowed.IsError, "user with games access was denied")

	// Check a mutating tool too. Fill required args, or schema validation rejects
	// the call before RequireAppAccess runs.
	deniedToolArgs := map[string]any{
		"learningpaths_get_path":    map[string]any{"id": uuid.NewString()},
		"learningpaths_create_path": map[string]any{"title": "Hidden Path"},
		"recipes_create_recipe": map[string]any{
			"name": "Hidden Recipe", "steps": []string{}, "base_servings": 2,
			"ingredients": []any{},
		},
	}
	for _, name := range []string{
		"books_get_library", "recipes_list_recipes", "taste_list_favourite_shows",
		"learningpaths_get_path", "learningpaths_create_path",
		"recipes_create_recipe",
	} {
		//nolint:exhaustruct // name + optional arguments are all a call needs
		res, callErr := session.CallTool(ctx, &mcp.CallToolParams{
			Name:      name,
			Arguments: deniedToolArgs[name],
		})
		assert.Containsf(t, strings.ToLower(toolMessage(res, callErr)),
			"access to", "expected %s to be denied", name)
	}
}

// TestAppsMCPObservabilityToolNonAdmin: non-admins are denied.
func TestAppsMCPObservabilityToolNonAdmin(t *testing.T) {
	demoteToUser(t)

	session := appsMCPSession(t, accessToken.Value)
	//nolint:exhaustruct // only the tool name is required to call it
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "get_job_stats",
	})

	// Accept a protocol error or an error result, but require the denial.
	if err != nil {
		assert.Contains(t, strings.ToLower(err.Error()), "admin")
		return
	}
	require.True(t, res.IsError)
	require.Len(t, res.Content, 1)
	text, ok := res.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	assert.Contains(t, strings.ToLower(text.Text), "admin")
}

// TestAppsMCPObservabilityToolReturnsData checks one tool end-to-end.
func TestAppsMCPObservabilityToolReturnsData(t *testing.T) {
	withoutMonitoredRepos(t)
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/repos/o/r/pulls":
				_, _ = w.Write([]byte(`[
					{"number":3,"title":"MCPBroken","html_url":"u",
					 "updated_at":"2026-07-01T00:00:00Z",
					 "user":{"login":"alice"},"head":{"sha":"sha1"},
					 "labels":[{"name":"dependencies"}]}
				]`))
			case "/repos/o/r/commits/sha1/check-runs":
				_, _ = w.Write([]byte(`{"check_runs":[
					{"name":"ci-pass","status":"completed","conclusion":"failure",
					 "html_url":"u"}
				]}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
	t.Cleanup(srv.Close)
	github.SetBaseURL(srv.URL)
	t.Cleanup(func() { github.SetBaseURL("https://api.github.com") })
	testApp.githubClient = github.New(
		logging.NewNopLogger(), stubTok("tok"),
		testConfigJSON(t, map[string]string{"repo": "o/r"}),
	)

	session := appsMCPSession(t, accessToken.Value)
	//nolint:exhaustruct // only the tool name is required to call it
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "get_failing_pull_requests",
	})
	require.NoError(t, err)
	assert.False(t, res.IsError)

	require.Len(t, res.Content, 1)
	text, ok := res.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	assert.Contains(t, text.Text, "MCPBroken")
	assert.Contains(t, text.Text, `"configured":true`)
}
