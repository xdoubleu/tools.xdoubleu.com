package factory_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factory "tools.xdoubleu.com/apps/factory/api"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/mcptools"
)

const agentUserID = "9b7c3f0e-52d6-4f1c-8a58-1f4e2d7b6a11"

// asUser is a caller of the given role; an agent holds the factory app, as an
// account made by a person does.
func asUser(role domain.Role) *domain.User {
	grants := []string(nil)
	if role == domain.RoleAgent {
		grants = []string{"factory"}
	}
	return &domain.User{
		ID: agentUserID, Email: "agent@agent.invalid", Role: role,
		AppAccess: grants, WriteAccess: grants, PrincipalID: "",
		HasMFA: false, DisplayName: "",
	}
}

// mcpSessionAs serves the factory's MCP tools to a client whose calls carry
// the given user.
func mcpSessionAs(t *testing.T, user *domain.User) *mcp.ClientSession {
	t.Helper()
	return mcpSessionOn(t, newApp(true, constants.ChannelBrowser), user)
}

// mcpSessionOn is mcpSessionAs on a given app.
func mcpSessionOn(
	t *testing.T,
	app *factory.Factory,
	user *domain.User,
) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()

	//nolint:exhaustruct // only Name/Version identify the test server
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	app.RegisterMCPTools(mcptools.NewTools(srv, access.Of("factory")))
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			ctx = context.WithValue(ctx, constants.UserContextKey, *user)
			return next(ctx, method, req)
		}
	})

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := srv.Connect(ctx, serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = serverSession.Close() })

	//nolint:exhaustruct // only Name/Version identify the test client
	client := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func callTool(
	t *testing.T, session *mcp.ClientSession, name string, args map[string]any,
) (map[string]any, error) {
	t.Helper()
	//nolint:exhaustruct // name and arguments are all a call needs
	res, err := session.CallTool(context.Background(),
		&mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return nil, err
	}
	if res.IsError {
		return nil, assert.AnError
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	var out map[string]any
	require.NoError(t, json.Unmarshal([]byte(text.Text), &out))
	return out, nil
}

// at follows keys (strings) and indexes (ints) down a decoded JSON value.
func at(t *testing.T, v any, path ...any) any {
	t.Helper()
	for _, step := range path {
		switch key := step.(type) {
		case string:
			m, ok := v.(map[string]any)
			require.True(t, ok, "%v is not an object at %q", v, key)
			v = m[key]
		case int:
			l, ok := v.([]any)
			require.True(t, ok, "%v is not a list at %d", v, key)
			require.Greater(t, len(l), key)
			v = l[key]
		}
	}
	return v
}

func str(t *testing.T, v any, path ...any) string {
	t.Helper()
	s, ok := at(t, v, path...).(string)
	require.True(t, ok, "not a string at %v", path)
	return s
}

func TestAgentSeesTheBoardTools(t *testing.T) {
	session := mcpSessionAs(t, asUser(domain.RoleAgent))

	list, err := session.ListTools(context.Background(), nil)
	require.NoError(t, err)
	names := []string{}
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	assert.ElementsMatch(t, []string{
		"factory_list_repos", "factory_list_tasks", "factory_get_task", "factory_get_job",
		"factory_create_task", "factory_comment_task", "factory_move_task",
		"factory_update_task", "factory_move_tasks", "factory_list_routines",
		"factory_set_routine", "factory_run_routine", "factory_delete_routine",
		"factory_job_alert", "factory_job_progress", "factory_job_stats",
	}, names)
}

func TestAgentNamesTheRepoByItsRemote(t *testing.T) {
	browserClient(t)
	session := mcpSessionAs(t, asUser(domain.RoleAgent))

	created, err := callTool(t, session, "factory_create_task", map[string]any{
		"repo_id": "XDoubleu/tools.xdoubleu.com", "title": "by remote",
	})
	require.NoError(t, err)
	assert.Equal(t, seededRepoID(t), str(t, created, "task", "repoId"))

	_, err = callTool(t, session, "factory_create_task", map[string]any{
		"repo_id": "xdoubleu/unknown", "title": "x",
	})
	assert.Error(t, err)
}

func TestAgentUpdatesATaskKeepingWhatItLeavesOut(t *testing.T) {
	browserClient(t)
	session := mcpSessionAs(t, asUser(domain.RoleAgent))
	created, err := callTool(t, session, "factory_create_task", map[string]any{
		"repo_id": seededRepoID(t), "title": "Old title", "body": "old body",
		"priority": "p1", "labels": []string{"docs", "Platform"},
	})
	require.NoError(t, err)
	id := str(t, created, "task", "id")

	updated, err := callTool(t, session, "factory_update_task", map[string]any{
		"id": id, "title": "New title",
		"add_labels": []string{"epic:x", "DOCS"}, "remove_labels": []string{"platform"},
	})
	require.NoError(t, err)
	assert.Equal(t, "New title", str(t, updated, "task", "title"))
	assert.Equal(t, "old body", str(t, updated, "task", "body"))
	assert.Equal(t, "TASK_PRIORITY_P1", str(t, updated, "task", "priority"))
	assert.Equal(t, []any{"docs", "epic:x"}, at(t, updated, "task", "labels"))
	assert.Equal(t, "TASK_STATUS_BACKLOG", str(t, updated, "task", "status"))

	rewritten, err := callTool(t, session, "factory_update_task",
		map[string]any{"id": id, "body": "new body", "priority": "p0"})
	require.NoError(t, err)
	assert.Equal(t, "new body", str(t, rewritten, "task", "body"))
	assert.Equal(t, "TASK_PRIORITY_P0", str(t, rewritten, "task", "priority"))

	// Every column allows every edit: a Ready and an In progress task alike.
	for _, status := range []string{"ready", "in_progress"} {
		_, err = testDB.Exec(context.Background(),
			`UPDATE factory.tasks SET status = $2 WHERE id = $1`, taskKey(t, id), status)
		require.NoError(t, err)
		edited, editErr := callTool(t, session, "factory_update_task",
			map[string]any{"id": id, "title": "title in " + status,
				"body": "body in " + status, "add_labels": []string{"extra"}})
		require.NoError(t, editErr)
		assert.Equal(t, "title in "+status, str(t, edited, "task", "title"))
		assert.Equal(t, "body in "+status, str(t, edited, "task", "body"))
	}

	_, err = callTool(t, session, "factory_update_task",
		map[string]any{"id": id, "priority": "urgent"})
	require.Error(t, err)
	_, err = callTool(t, session, "factory_update_task",
		map[string]any{"id": "00000000-0000-0000-0000-000000000000", "title": "x"})
	require.Error(t, err)
}

func TestAgentMovesManyTasksAndHearsWhichFailed(t *testing.T) {
	browserClient(t)
	session := mcpSessionAs(t, asUser(domain.RoleAgent))
	repoID := seededRepoID(t)
	ids := []string{}
	for _, title := range []string{"one", "two"} {
		created, err := callTool(t, session, "factory_create_task",
			map[string]any{"repo_id": repoID, "title": title})
		require.NoError(t, err)
		ids = append(ids, str(t, created, "task", "id"))
	}
	missing := "00000000-0000-0000-0000-000000000000"

	res, err := callTool(t, session, "factory_move_tasks", map[string]any{
		"ids": append(ids, ids[0], missing, "nope"), "status": "done",
	})
	require.NoError(t, err)
	assert.ElementsMatch(t, []any{ids[0], ids[1]}, at(t, res, "moved"))
	failed, ok := at(t, res, "failed").([]any)
	require.True(t, ok)
	assert.Len(t, failed, 2)
	assert.Nil(t, at(t, res, "task"), "the result carries ids, not task bodies")

	var done int
	require.NoError(t, testDB.QueryRow(context.Background(),
		`SELECT count(*) FROM factory.tasks WHERE status = 'done'`).Scan(&done))
	assert.Equal(t, 2, done)
}

func TestBulkMoveRefusesBadInput(t *testing.T) {
	browserClient(t)
	session := mcpSessionAs(t, asUser(domain.RoleAgent))
	created, err := callTool(t, session, "factory_create_task",
		map[string]any{"repo_id": seededRepoID(t), "title": "needs a human"})
	require.NoError(t, err)
	id := str(t, created, "task", "id")

	for name, args := range map[string]map[string]any{
		"no ids":    {"ids": []string{}, "status": "done"},
		"too many":  {"ids": make([]string, 201), "status": "done"},
		"bad state": {"ids": []string{id}, "status": "later"},
	} {
		_, callErr := callTool(t, session, "factory_move_tasks", args)
		assert.Error(t, callErr, name)
	}

	var status string
	require.NoError(t, testDB.QueryRow(context.Background(),
		`SELECT status FROM factory.tasks WHERE id = $1`, taskKey(t, id)).Scan(&status))
	assert.Equal(t, "backlog", status)

	// Exactly 200 ids is still accepted; each unknown one just fails.
	ids := make([]string, 200)
	for i := range ids {
		ids[i] = uuid.NewString()
	}
	res, err := callTool(t, session, "factory_move_tasks",
		map[string]any{"ids": ids, "status": "done"})
	require.NoError(t, err)
	failed, ok := at(t, res, "failed").([]any)
	require.True(t, ok)
	assert.Len(t, failed, 200)
}

func TestAgentFilesCommentsAndMovesATask(t *testing.T) {
	browserClient(t) // empties the board
	session := mcpSessionAs(t, asUser(domain.RoleAgent))
	repoID := seededRepoID(t)

	created, err := callTool(t, session, "factory_create_task", map[string]any{
		"repo_id": repoID, "title": "  Fix flaky test ", "body": "details",
		"priority": "p1", "labels": []string{"bug", "other"},
	})
	require.NoError(t, err)
	id := str(t, created, "task", "id")
	assert.Equal(t, "Fix flaky test", str(t, created, "task", "title"))
	assert.Equal(t, "TASK_STATUS_BACKLOG", str(t, created, "task", "status"))
	assert.Equal(t, "TASK_PRIORITY_P1", str(t, created, "task", "priority"))
	assert.Equal(t, "agent:"+agentUserID, str(t, created, "task", "createdBy"))
	assert.Equal(t, repoID, str(t, created, "task", "repoId"))

	_, err = callTool(t, session, "factory_comment_task",
		map[string]any{"task_id": id, "body": "On it"})
	require.NoError(t, err)

	moved, err := callTool(t, session, "factory_move_task",
		map[string]any{"id": id, "status": "in_progress"})
	require.NoError(t, err)
	assert.Equal(t, "TASK_STATUS_IN_PROGRESS", str(t, moved, "task", "status"))

	got, err := callTool(t, session, "factory_get_task", map[string]any{"id": id})
	require.NoError(t, err)
	assert.Equal(t, "details", str(t, got, "task", "body"))
	assert.Len(t, at(t, got, "comments"), 1)
	assert.Equal(t, "agent:"+agentUserID, str(t, got, "comments", 0, "author"))
	assert.Equal(t, "On it", str(t, got, "comments", 0, "body"))
	assert.Regexp(t, `^T-[0-9]+$`, id)

	for _, ref := range []string{strings.TrimPrefix(id, "T-")} {
		byRef, refErr := callTool(t, session, "factory_get_task", map[string]any{"id": ref})
		require.NoError(t, refErr, ref)
		assert.Equal(t, id, str(t, byRef, "task", "id"), ref)
	}
}

func TestAnAgentCannotMoveATaskToReady(t *testing.T) {
	browserClient(t)
	session := mcpSessionAs(t, asUser(domain.RoleAgent))
	created, err := callTool(t, session, "factory_create_task", map[string]any{
		"repo_id": seededRepoID(t), "title": "agent approved",
	})
	require.NoError(t, err)
	id := str(t, created, "task", "id")

	_, err = callTool(t, session, "factory_move_task",
		map[string]any{"id": id, "status": "ready"})
	require.Error(t, err)
	many, err := callTool(t, session, "factory_move_tasks",
		map[string]any{"ids": []string{id}, "status": "ready"})
	require.NoError(t, err, "a bulk move reports a refusal per task")
	assert.Empty(t, many["moved"])
	assert.Len(t, many["failed"], 1)

	var status string
	require.NoError(t, testDB.QueryRow(context.Background(),
		`SELECT status FROM factory.tasks WHERE id = $1`, taskKey(t, id)).Scan(&status))
	assert.Equal(t, "backlog", status)
}

func TestAgentCreatesEnablesAndRunsARoutineAndIsRecorded(t *testing.T) {
	routineEnv(t)
	session := mcpSessionAs(t, asUser(domain.RoleAgent))

	saved, err := callTool(t, session, "factory_set_routine", map[string]any{
		"name": "sweep", "repo_id": seededRepoID(t),
		"enabled": true, "interval_minutes": 1440,
	})
	require.NoError(t, err)
	assert.Equal(t, "sweep", str(t, saved, "routine", "name"))

	var by string
	require.NoError(t, testDB.QueryRow(context.Background(),
		`SELECT updated_by FROM factory.routines WHERE name = 'sweep'`).Scan(&by))
	assert.Contains(t, by, "agent:")

	listed, err := callTool(t, session, "factory_list_routines", nil)
	require.NoError(t, err)
	assert.Equal(t, "sweep", str(t, listed, "routines", 0, "name"))

	ran, err := callTool(t, session, "factory_run_routine",
		map[string]any{"name": "sweep", "repo_id": seededRepoID(t)})
	require.NoError(t, err)
	assert.Equal(t, "sweep", str(t, ran, "job", "routine"))
	var createdBy string
	require.NoError(t, testDB.QueryRow(context.Background(),
		`SELECT created_by FROM factory.jobs WHERE routine = 'sweep'`).Scan(&createdBy))
	assert.Contains(t, createdBy, "agent:")

	_, err = callTool(t, session, "factory_set_routine", map[string]any{
		"name": "Bad Name", "repo_id": seededRepoID(t),
	})
	require.Error(t, err)
}

func TestRoutineToolsRefuseABadRepoAndAnUnknownRoutine(t *testing.T) {
	routineEnv(t)
	session := mcpSessionAs(t, asUser(domain.RoleAgent))

	_, err := callTool(t, session, "factory_set_routine",
		map[string]any{"name": "sweep", "repo_id": "not-an-id"})
	require.Error(t, err)
	_, err = callTool(t, session, "factory_set_routine",
		map[string]any{
			"name": "sweep", "repo_id": uuid.NewString(),
			"enabled": true, "interval_minutes": 60,
		})
	require.Error(t, err)
	_, err = callTool(t, session, "factory_run_routine",
		map[string]any{"name": "missing"})
	require.Error(t, err)
	_, err = callTool(t, session, "factory_delete_routine",
		map[string]any{"name": "missing"})
	require.Error(t, err)
}

func TestListTasksFiltersAndOmitsBodies(t *testing.T) {
	browserClient(t)
	session := mcpSessionAs(t, asUser(domain.RoleAgent))
	repoID := seededRepoID(t)
	first, err := callTool(t, session, "factory_create_task", map[string]any{
		"repo_id": repoID, "title": "first", "body": "long body",
	})
	require.NoError(t, err)
	_, err = callTool(t, session, "factory_create_task",
		map[string]any{"repo_id": repoID, "title": "second"})
	require.NoError(t, err)
	_, err = callTool(t, session, "factory_move_task", map[string]any{
		"id": str(t, first, "task", "id"), "status": "done",
	})
	require.NoError(t, err)

	all, err := callTool(t, session, "factory_list_tasks", map[string]any{})
	require.NoError(t, err)
	assert.Len(t, at(t, all, "tasks"), 2)
	for i := range 2 {
		assert.Nil(t, at(t, all, "tasks", i, "body"))
	}

	done, err := callTool(t, session, "factory_list_tasks",
		map[string]any{"status": "done"})
	require.NoError(t, err)
	assert.Len(t, at(t, done, "tasks"), 1)
	assert.Equal(t, "first", str(t, done, "tasks", 0, "title"))

	other, err := callTool(t, session, "factory_list_tasks",
		map[string]any{"repo_id": "00000000-0000-0000-0000-000000000000"})
	require.NoError(t, err)
	assert.Nil(t, at(t, other, "tasks"))

	// The filter is by id, whatever its letter case; a bad id is an error, not
	// an empty list.
	same, err := callTool(t, session, "factory_list_tasks",
		map[string]any{"repo_id": strings.ToUpper(repoID)})
	require.NoError(t, err)
	assert.Len(t, at(t, same, "tasks"), 2)
	_, err = callTool(t, session, "factory_list_tasks",
		map[string]any{"repo_id": "not-a-uuid"})
	assert.Error(t, err)

	_, err = callTool(t, session, "factory_list_tasks",
		map[string]any{"status": "archived"})
	assert.Error(t, err)
}

func TestListTasksFindsATaskByLabelAndText(t *testing.T) {
	browserClient(t)
	session := mcpSessionAs(t, asUser(domain.RoleAgent))
	repoID := seededRepoID(t)
	for _, in := range []map[string]any{
		{"repo_id": repoID, "title": "Fix login", "labels": []string{"Bug"},
			"body": "Sentry: https://example.sentry.io/issues/42/"},
		{"repo_id": repoID, "title": "Add dark mode", "labels": []string{"enhancement"},
			"body": "Needs a toggle"},
	} {
		_, err := callTool(t, session, "factory_create_task", in)
		require.NoError(t, err)
	}
	titles := func(args map[string]any) []string {
		out, err := callTool(t, session, "factory_list_tasks", args)
		require.NoError(t, err)
		found := []string{}
		if tasks, ok := at(t, out, "tasks").([]any); ok {
			for i := range tasks {
				found = append(found, str(t, out, "tasks", i, "title"))
			}
		}
		return found
	}

	assert.Equal(t, []string{"Fix login"}, titles(map[string]any{"label": "bug"}))
	assert.Equal(t, []string{"Fix login"},
		titles(map[string]any{"query": "SENTRY.IO/issues/42"}), "body, any case")
	assert.Equal(t, []string{"Add dark mode"}, titles(map[string]any{"query": "dark"}),
		"title")
	assert.Empty(t, titles(map[string]any{"query": "no such text"}))
	assert.Empty(t, titles(map[string]any{"label": "bug", "query": "dark"}),
		"both must match")
	assert.Len(t, titles(map[string]any{"label": "", "query": ""}), 2)
}

func TestListReposGivesAgentsTheRepoBasics(t *testing.T) {
	session := mcpSessionAs(t, asUser(domain.RoleAgent))

	out, err := callTool(t, session, "factory_list_repos", map[string]any{})
	require.NoError(t, err)

	repos, ok := at(t, out, "repos").([]any)
	require.True(t, ok)
	found := false
	for i := range repos {
		if str(t, out, "repos", i, "name") != "tools.xdoubleu.com" {
			continue
		}
		found = true
		assert.Equal(t, seededRepoID(t), str(t, out, "repos", i, "id"))
		assert.Equal(t, "xdoubleu", str(t, out, "repos", i, "owner"))
		assert.Equal(t, "main", str(t, out, "repos", i, "defaultBranch"))
	}
	assert.True(t, found)
}

func TestListReposShowsTheReviewPolicy(t *testing.T) {
	setRequireReview(t)
	session := mcpSessionAs(t, asUser(domain.RoleAgent))

	out, err := callTool(t, session, "factory_list_repos", map[string]any{})
	require.NoError(t, err)

	repos, ok := at(t, out, "repos").([]any)
	require.True(t, ok)
	for i := range repos {
		if str(t, out, "repos", i, "name") == "tools.xdoubleu.com" {
			assert.Equal(t, true, at(t, out, "repos", i, "requireReview"))
		}
	}
}

func TestToolInputErrors(t *testing.T) {
	browserClient(t)
	session := mcpSessionAs(t, asUser(domain.RoleAgent))
	repoID := seededRepoID(t)
	missing := "00000000-0000-0000-0000-000000000000"
	create := func(repo, title string) map[string]any {
		return map[string]any{"repo_id": repo, "title": title}
	}
	comment := func(id, body string) map[string]any {
		return map[string]any{"task_id": id, "body": body}
	}
	move := func(id, status string) map[string]any {
		return map[string]any{"id": id, "status": status}
	}

	for name, tc := range map[string]struct {
		tool string
		args map[string]any
	}{
		"create without a title":  {"factory_create_task", create(repoID, " ")},
		"create with a bad repo":  {"factory_create_task", create("nope", "x")},
		"create for unknown repo": {"factory_create_task", create(missing, "x")},
		"create with bad priority": {"factory_create_task", map[string]any{
			"repo_id": repoID, "title": "x", "priority": "urgent",
		}},
		"get a bad id":       {"factory_get_task", map[string]any{"id": "nope"}},
		"get an unknown id":  {"factory_get_task", map[string]any{"id": missing}},
		"comment a bad id":   {"factory_comment_task", comment("nope", "x")},
		"comment unknown":    {"factory_comment_task", comment(missing, "x")},
		"blank comment":      {"factory_comment_task", comment(missing, " ")},
		"move a bad id":      {"factory_move_task", move("nope", "done")},
		"move unknown":       {"factory_move_task", move(missing, "done")},
		"move to bad status": {"factory_move_task", move(missing, "later")},
	} {
		_, err := callTool(t, session, tc.tool, tc.args)
		assert.Error(t, err, name)
	}
}

func TestCallersWithoutTheGrantAreRefusedTheBoardTools(t *testing.T) {
	browserClient(t)
	agent := mcpSessionAs(t, asUser(domain.RoleAgent))
	repoID := seededRepoID(t)
	created, err := callTool(t, agent, "factory_create_task",
		map[string]any{"repo_id": repoID, "title": "agent task"})
	require.NoError(t, err)
	id := str(t, created, "task", "id")

	// Every call is valid, so only the role can refuse it.
	for _, role := range []domain.Role{
		domain.RoleUser, domain.RoleService,
	} {
		session := mcpSessionAs(t, asUser(role))
		for _, tc := range []struct {
			tool string
			args map[string]any
		}{
			{"factory_list_repos", map[string]any{}},
			{"factory_list_tasks", map[string]any{}},
			{"factory_get_task", map[string]any{"id": id}},
			{"factory_create_task", map[string]any{"repo_id": repoID, "title": "sneaky"}},
			{"factory_comment_task", map[string]any{"task_id": id, "body": "sneaky"}},
			{"factory_move_task", map[string]any{"id": id, "status": "done"}},
			{"factory_update_task", map[string]any{"id": id, "title": "sneaky"}},
			{"factory_move_tasks", map[string]any{"ids": []string{id}, "status": "done"}},
		} {
			_, callErr := callTool(t, session, tc.tool, tc.args)
			assert.Error(t, callErr, string(role)+" "+tc.tool)
		}
	}

	var tasks, comments int
	var status string
	require.NoError(t, testDB.QueryRow(context.Background(), `
		SELECT (SELECT count(*) FROM factory.tasks),
		       (SELECT count(*) FROM factory.task_comments),
		       (SELECT status FROM factory.tasks WHERE id = $1)`, taskKey(t, id),
	).Scan(&tasks, &comments, &status))
	assert.Equal(t, 1, tasks)
	assert.Zero(t, comments)
	assert.Equal(t, "backlog", status)
}

func TestPeopleWithTheGrantUseTheBoardTools(t *testing.T) {
	browserClient(t)
	person := asUser(domain.RoleUser)
	person.AppAccess, person.WriteAccess = []string{"factory"}, []string{"factory"}
	session := mcpSessionAs(t, person)

	created, err := callTool(t, session, "factory_create_task",
		map[string]any{"repo_id": seededRepoID(t), "title": "person task"})
	require.NoError(t, err)
	id := str(t, created, "task", "id")

	_, err = callTool(t, session, "factory_comment_task",
		map[string]any{"task_id": id, "body": "hello"})
	require.NoError(t, err)
	_, err = callTool(t, session, "factory_move_task",
		map[string]any{"id": id, "status": "in_review"})
	require.NoError(t, err)

	// Ready needs the admin role; routines that or an agent account.
	_, err = callTool(t, session, "factory_move_task",
		map[string]any{"id": id, "status": "ready"})
	assert.Error(t, err)
	_, err = callTool(t, session, "factory_run_routine", map[string]any{"name": "x"})
	assert.Error(t, err)
}

func TestAnAdminMarksATaskReadyOverMCP(t *testing.T) {
	browserClient(t)
	session := mcpSessionAs(t, asUser(domain.RoleAdmin))

	created, err := callTool(t, session, "factory_create_task",
		map[string]any{"repo_id": seededRepoID(t), "title": "admin task"})
	require.NoError(t, err)
	id := str(t, created, "task", "id")

	moved, err := callTool(t, session, "factory_move_task",
		map[string]any{"id": id, "status": "ready"})
	require.NoError(t, err)
	assert.Equal(t, "TASK_STATUS_READY", str(t, moved, "task", "status"))
}

func TestAgentNeedsTheFactoryGrantAndWriteLevel(t *testing.T) {
	browserClient(t)
	noGrant := asUser(domain.RoleAgent)
	noGrant.AppAccess, noGrant.WriteAccess = nil, nil
	_, err := callTool(t, mcpSessionAs(t, noGrant), "factory_list_tasks", map[string]any{})
	require.Error(t, err)

	readOnly := asUser(domain.RoleAgent)
	readOnly.WriteAccess = nil
	session := mcpSessionAs(t, readOnly)
	_, err = callTool(t, session, "factory_list_tasks", map[string]any{})
	require.NoError(t, err)
	_, err = callTool(t, session, "factory_create_task", map[string]any{
		"repo_id": seededRepoID(t), "title": "read-only can't",
	})
	require.Error(t, err)
}

func TestMoveTaskDescriptionAllowsReady(t *testing.T) {
	session := mcpSessionAs(t, asUser(domain.RoleAgent))
	list, err := session.ListTools(context.Background(), nil)
	require.NoError(t, err)
	for _, tool := range list.Tools {
		if tool.Name != "factory_move_task" {
			continue
		}
		assert.NotContains(t, tool.Description, "only a person")
		assert.Contains(t, tool.Description, "ready")
		schema, mErr := json.Marshal(tool.InputSchema)
		require.NoError(t, mErr)
		assert.Contains(t, string(schema), "backlog, ready, in_progress")
		return
	}
	t.Fatal("factory_move_task not listed")
}
