package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	todos "tools.xdoubleu.com/apps/todos/api"
	todoshttp "tools.xdoubleu.com/apps/todos/api/inbound/http"
	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/factoryboard"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/service"
)

type boardClient struct {
	t   *testing.T
	url string
}

func newBoardClient(t *testing.T) boardClient {
	t.Helper()
	mux := http.NewServeMux()
	todos.Standalone{Todos: testApp}.Routes("todos", gate.New(
		mux, logging.NewNopLogger(), service.Visitor{}, access.Of("todos"),
	))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	todostest.Clean(t, testDB)
	return boardClient{t: t, url: ts.URL}
}

func (c boardClient) send(
	method, path, userID, groups string, board bool, in any,
) (int, string) {
	c.t.Helper()
	var sent bytes.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		require.NoError(c.t, err)
		sent = *bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.url+path, &sent)
	require.NoError(c.t, err)
	req.Header.Set("Content-Type", "application/json")
	if userID != "" {
		req.Header.Set("X-User-Id", userID)
	}
	if groups != "" {
		req.Header.Set("X-User-Groups", groups)
	}
	if board {
		req.Header.Set(todoshttp.BoardHeader, "factory")
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(c.t, err)
	defer res.Body.Close()
	var got bytes.Buffer
	_, err = got.ReadFrom(res.Body)
	require.NoError(c.t, err)
	return res.StatusCode, got.String()
}

func (c boardClient) admin(method, path string, board bool, in any) (int, string) {
	c.t.Helper()
	return c.send(method, path, todostest.UserID, "tools_admin", board, in)
}

func TestStandaloneDirectPath(t *testing.T) {
	assert.Equal(t, "/board-hooks/", todos.Standalone{Todos: testApp}.DirectPath())
}

func TestFactoryBoardIsOnlyForAdmins(t *testing.T) {
	c := newBoardClient(t)

	// A Todos user outside the admin group can neither read nor write the board.
	for _, tc := range []struct {
		method, path string
		in           any
	}{
		{http.MethodGet, "/projects", nil},
		{http.MethodGet, "/tasks?projectId=" + factoryboard.ProjectID, nil},
		{http.MethodPost, "/tasks", body{"title": "x"}},
		{http.MethodGet, "/sections?projectId=" + factoryboard.ProjectID, nil},
	} {
		status, raw := c.send(
			tc.method, tc.path, todostest.UserID, "todos", true, tc.in,
		)
		assert.Equal(t, http.StatusForbidden, status, raw)
	}
	// Another board value is refused too.
	status, _ := c.send(http.MethodGet, "/projects", todostest.UserID,
		"tools_admin", false, nil)
	require.Equal(t, http.StatusOK, status)
	req, err := http.NewRequest(http.MethodGet, c.url+"/projects", nil)
	require.NoError(t, err)
	req.Header.Set("X-User-Id", todostest.UserID)
	req.Header.Set("X-User-Groups", "tools_admin")
	req.Header.Set(todoshttp.BoardHeader, "other")
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	assert.Equal(t, http.StatusForbidden, res.StatusCode)

	// The admin's own lists don't contain the Factory project.
	status, raw := c.admin(http.MethodGet, "/projects", false, nil)
	require.Equal(t, http.StatusOK, status, raw)
	var own []todoshttp.Tag
	require.NoError(t, json.Unmarshal([]byte(raw), &own))
	assert.NotContains(t, own, todoshttp.Tag{
		ID: factoryboard.ProjectID, Name: "Factory", Color: "",
	})
}

func TestFactoryBoardActions(t *testing.T) {
	c := newBoardClient(t)

	status, raw := c.admin(http.MethodGet, "/projects", true, nil)
	require.Equal(t, http.StatusOK, status, raw)
	var projects []todoshttp.Tag
	require.NoError(t, json.Unmarshal([]byte(raw), &projects))
	require.Equal(t, []todoshttp.Tag{{
		ID: factoryboard.ProjectID, Name: "Factory", Color: "",
	}}, projects)

	status, raw = c.admin(
		http.MethodGet, "/sections?projectId="+factoryboard.ProjectID, true, nil,
	)
	require.Equal(t, http.StatusOK, status, raw)
	var sections []todoshttp.Section
	require.NoError(t, json.Unmarshal([]byte(raw), &sections))
	var names []string
	for _, section := range sections {
		names = append(names, section.Name)
	}
	assert.Equal(t, []string{
		"Backlog", "Ready", "In progress", "In review", "Needs you",
		"Testing", "Done",
	}, names)
	ready := sections[1]

	status, raw = c.admin(http.MethodPost, "/tasks", true, body{
		"title": "Ship the board", "projectId": factoryboard.ProjectID,
		"sectionId": ready.ID, "priority": 2,
	})
	require.Equal(t, http.StatusCreated, status, raw)
	var task todoshttp.Task
	require.NoError(t, json.Unmarshal([]byte(raw), &task))
	assert.Equal(t, factoryboard.ProjectID, task.ProjectID)
	assert.Equal(t, ready.ID, task.SectionID)

	// The task belongs to the system owner, not to the admin.
	status, _ = c.admin(http.MethodGet, "/tasks/"+task.ID, false, nil)
	assert.Equal(t, http.StatusNotFound, status)
	status, raw = c.admin(http.MethodGet, "/tasks/"+task.ID, true, nil)
	require.Equal(t, http.StatusOK, status, raw)

	status, raw = c.admin(http.MethodPost, "/tasks/"+task.ID+"/comments", true,
		body{"body": "A note"})
	require.Equal(t, http.StatusCreated, status, raw)
	var comment todoshttp.Comment
	require.NoError(t, json.Unmarshal([]byte(raw), &comment))
	assert.Equal(t, todostest.UserID, comment.Author)
	assert.Equal(t, "A note", comment.Body)

	status, raw = c.admin(http.MethodPut, "/tasks/"+task.ID+"/done", true,
		body{"done": true})
	require.Equal(t, http.StatusOK, status, raw)
	var done todoshttp.Task
	require.NoError(t, json.Unmarshal([]byte(raw), &done))
	assert.True(t, done.Done)

	// A section can be renamed through the same board context.
	status, raw = c.admin(http.MethodPost, "/sections", true, body{
		"projectId": factoryboard.ProjectID, "name": "Triage", "position": 7,
	})
	require.Equal(t, http.StatusCreated, status, raw)
	var added todoshttp.Section
	require.NoError(t, json.Unmarshal([]byte(raw), &added))
	status, _ = c.admin(http.MethodDelete, "/sections/"+added.ID, true, nil)
	assert.Equal(t, http.StatusNoContent, status)
}

func TestBoardHookIngest(t *testing.T) {
	c := newBoardClient(t)
	path := "/board-hooks/" + testBoardHookKey + "/" + factoryboard.HookID

	// The hook needs no user headers and creates in the Factory project.
	status, raw := c.send(http.MethodPost, path, "", "", false, body{
		"externalId": "alert-1", "title": "Disk full",
		"description": "root at 95%", "section": "ready", "priority": 3,
		"comment": "firing",
	})
	require.Equal(t, http.StatusOK, status, raw)
	var got todoshttp.Ingested
	require.NoError(t, json.Unmarshal([]byte(raw), &got))
	assert.True(t, got.Created)
	assert.Equal(t, factoryboard.ProjectID, got.Task.ProjectID)
	assert.Equal(t, "Ready", c.sectionName(got.Task.SectionID))
	require.NotNil(t, got.Comment)
	assert.Equal(t, "Alerts", got.Comment.Author)
	assert.Equal(t, "firing", got.Comment.Body)

	var owner string
	require.NoError(t, testDB.QueryRow(context.Background(),
		"SELECT owner_user_id FROM todos.tasks WHERE id = $1", got.Task.ID,
	).Scan(&owner))
	assert.Equal(t, factoryboard.Owner, owner)

	status, raw = c.send(http.MethodPost, path, "", "", false, body{
		"externalId": "alert-1", "description": "root at 99%",
	})
	require.Equal(t, http.StatusOK, status, raw)
	var updated todoshttp.Ingested
	require.NoError(t, json.Unmarshal([]byte(raw), &updated))
	assert.False(t, updated.Created)
	assert.Equal(t, got.Task.ID, updated.Task.ID)
	assert.Equal(t, "root at 99%", updated.Task.Description)

	for _, bad := range []string{
		"/board-hooks/wrong/" + factoryboard.HookID,
		"/board-hooks/" + testBoardHookKey + "/00000000-0000-0000-0000-000000000001",
		"/board-hooks/" + testBoardHookKey + "/nope",
	} {
		got, _ := c.send(http.MethodPost, bad, "", "", false,
			body{"title": "x"})
		if bad == "/board-hooks/wrong/"+factoryboard.HookID {
			assert.Equal(t, http.StatusUnauthorized, got, bad)
		} else {
			assert.Equal(t, http.StatusNotFound, got, bad)
		}
	}

	status, _ = c.send(http.MethodPost, path, "", "", false, body{
		"externalId": "alert-1", "title": " ",
	})
	assert.Equal(t, refused, status)
}

func (c boardClient) sectionName(id string) string {
	c.t.Helper()
	var name string
	require.NoError(c.t, testDB.QueryRow(context.Background(),
		"SELECT name FROM todos.sections WHERE id = $1", id).Scan(&name))
	return name
}
