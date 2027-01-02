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
	method, path, userID, groups string, in any,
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
	res, err := http.DefaultClient.Do(req)
	require.NoError(c.t, err)
	defer res.Body.Close()
	var got bytes.Buffer
	_, err = got.ReadFrom(res.Body)
	require.NoError(c.t, err)
	return res.StatusCode, got.String()
}

func (c boardClient) admin(method, path string, in any) (int, string) {
	c.t.Helper()
	return c.send(method, path, todostest.UserID,
		"todos,factory_admin", in)
}

func TestStandaloneDirectPath(t *testing.T) {
	assert.Equal(t, "/board-hooks/", todos.Standalone{Todos: testApp}.DirectPath())
}

func TestFactoryBoardIsOnlyForAdmins(t *testing.T) {
	c := newBoardClient(t)

	// Shared-project labels are not visible outside the project's group.
	var sharedLabelID string
	require.NoError(t, testDB.QueryRow(context.Background(), `
		INSERT INTO todos.labels (owner_user_id, name, color)
		VALUES ($1, 'platform', '')
		RETURNING id::text
	`, factoryboard.Owner).Scan(&sharedLabelID))
	status, raw := c.send(http.MethodGet, "/labels", todostest.UserID, "todos", nil)
	require.Equal(t, http.StatusOK, status, raw)
	var labels []todoshttp.Tag
	require.NoError(t, json.Unmarshal([]byte(raw), &labels))
	assert.NotContains(t, labels, todoshttp.Tag{
		ID: sharedLabelID, Name: "platform", Color: "", Locked: false,
	})

	// A Todos user outside the admin group can neither see nor change the board.
	status, raw = c.send(http.MethodGet, "/projects", todostest.UserID, "todos", nil)
	require.Equal(t, http.StatusOK, status, raw)
	var own []todoshttp.Tag
	require.NoError(t, json.Unmarshal([]byte(raw), &own))
	assert.NotContains(t, own, todoshttp.Tag{
		ID: factoryboard.ProjectID, Name: "Factory", Color: "", Locked: false,
	})

	status, raw = c.send(
		http.MethodGet, "/tasks?projectId="+factoryboard.ProjectID,
		todostest.UserID, "todos", nil,
	)
	require.Equal(t, http.StatusOK, status, raw)
	assert.JSONEq(t, "[]", raw)

	status, raw = c.send(
		http.MethodGet, "/sections?projectId="+factoryboard.ProjectID,
		todostest.UserID, "todos", nil,
	)
	require.Equal(t, http.StatusOK, status, raw)
	assert.JSONEq(t, "[]", raw)

	for _, tc := range []struct {
		method, path string
		in           any
	}{
		{http.MethodPost, "/tasks", body{
			"title": "x", "projectId": factoryboard.ProjectID,
		}},
		{http.MethodPost, "/sections", body{
			"projectId": factoryboard.ProjectID, "name": "x",
		}},
	} {
		status, raw = c.send(
			tc.method, tc.path, todostest.UserID, "todos", tc.in,
		)
		assert.Equal(t, http.StatusNotFound, status, raw)
	}
}

//nolint:funlen // one flow covers the shared board and its access rules
func TestFactoryBoardActions(t *testing.T) {
	c := newBoardClient(t)

	// Shared projects expose their owner's labels to the group.
	status, raw := c.admin(http.MethodGet, "/labels", nil)
	require.Equal(t, http.StatusOK, status, raw)
	var emptyLabels []todoshttp.Tag
	require.NoError(t, json.Unmarshal([]byte(raw), &emptyLabels))
	assert.Empty(t, emptyLabels)
	var sharedLabel todoshttp.Tag
	require.NoError(t, testDB.QueryRow(context.Background(), `
		INSERT INTO todos.labels (owner_user_id, name, color)
		VALUES ($1, 'platform', '')
		RETURNING id::text, name, color
	`, factoryboard.Owner).Scan(&sharedLabel.ID, &sharedLabel.Name, &sharedLabel.Color))
	status, raw = c.admin(http.MethodGet, "/labels", nil)
	require.Equal(t, http.StatusOK, status, raw)
	var labels []todoshttp.Tag
	require.NoError(t, json.Unmarshal([]byte(raw), &labels))
	assert.Equal(t, []todoshttp.Tag{sharedLabel}, labels)

	// The board is a normal project shared with the Factory admin group.
	// It is not a special header mode.
	status, raw = c.admin(http.MethodGet, "/projects", nil)
	require.Equal(t, http.StatusOK, status, raw)
	var projects []todoshttp.Tag
	require.NoError(t, json.Unmarshal([]byte(raw), &projects))
	require.Equal(t, []todoshttp.Tag{{
		ID: factoryboard.ProjectID, Name: "Factory", Color: "", Locked: true,
	}}, projects)
	status, raw = c.admin(
		http.MethodDelete, "/projects/"+factoryboard.ProjectID, nil,
	)
	assert.Equal(t, refused, status, raw)

	status, raw = c.admin(
		http.MethodGet, "/sections?projectId="+factoryboard.ProjectID, nil,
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

	status, raw = c.admin(http.MethodPost, "/tasks", body{
		"title": "Ship the board", "projectId": factoryboard.ProjectID,
		"sectionId": ready.ID, "priority": 2,
		"labelIds": []string{sharedLabel.ID},
	})
	require.Equal(t, http.StatusCreated, status, raw)
	var task todoshttp.Task
	require.NoError(t, json.Unmarshal([]byte(raw), &task))
	assert.Equal(t, factoryboard.ProjectID, task.ProjectID)
	assert.Equal(t, ready.ID, task.SectionID)
	assert.Equal(t, []string{sharedLabel.ID}, task.LabelIDs)

	status, raw = c.admin(http.MethodPut, "/tasks/"+task.ID, body{
		"title": "Ship the board", "projectId": factoryboard.ProjectID,
		"sectionId": ready.ID, "priority": 2,
		"labelIds": []string{sharedLabel.ID},
	})
	require.Equal(t, http.StatusOK, status, raw)
	var changed todoshttp.Task
	require.NoError(t, json.Unmarshal([]byte(raw), &changed))
	assert.Equal(t, []string{sharedLabel.ID}, changed.LabelIDs)

	// The task is created by the admin, not the system owner.
	var owner string
	require.NoError(t, testDB.QueryRow(context.Background(),
		"SELECT owner_user_id FROM todos.tasks WHERE id = $1", task.ID,
	).Scan(&owner))
	assert.Equal(t, todostest.UserID, owner)

	// Shared board tasks stay out of the admin's personal lists.
	status, raw = c.admin(http.MethodGet, "/tasks", nil)
	require.Equal(t, http.StatusOK, status, raw)
	assert.JSONEq(t, "[]", raw)
	status, raw = c.admin(
		http.MethodGet, "/tasks?projectId="+factoryboard.ProjectID, nil,
	)
	require.Equal(t, http.StatusOK, status, raw)
	var boardTasks []todoshttp.Task
	require.NoError(t, json.Unmarshal([]byte(raw), &boardTasks))
	require.Len(t, boardTasks, 1)
	assert.Equal(t, task.ID, boardTasks[0].ID)

	// Another admin acts on the same board, attributed to themselves.
	status, raw = c.send(http.MethodGet, "/tasks/"+task.ID,
		otherUserID, "todos,factory_admin", nil)
	require.Equal(t, http.StatusOK, status, raw)
	status, raw = c.send(http.MethodPost, "/tasks/"+task.ID+"/comments",
		otherUserID, "todos,factory_admin", body{"body": "A note"})
	require.Equal(t, http.StatusCreated, status, raw)
	var comment todoshttp.Comment
	require.NoError(t, json.Unmarshal([]byte(raw), &comment))
	assert.Equal(t, otherUserID, comment.Author)
	assert.Equal(t, "A note", comment.Body)

	status, raw = c.admin(http.MethodPost, "/tasks/"+task.ID+"/comments",
		body{"body": "From the first admin"})
	require.Equal(t, http.StatusCreated, status, raw)
	require.NoError(t, json.Unmarshal([]byte(raw), &comment))
	assert.Equal(t, todostest.UserID, comment.Author)

	// A non-admin still cannot read or change the board task.
	const nonAdminID = "5f1d2a10-4c5b-4e89-8ac4-92f5f7f9a1b2"
	for _, tc := range []struct {
		method, path string
		in           any
	}{
		{http.MethodGet, "/tasks/" + task.ID, nil},
		{http.MethodPut, "/tasks/" + task.ID + "/done", body{"done": true}},
		{http.MethodPost, "/tasks/" + task.ID + "/comments", body{"body": "x"}},
		{http.MethodGet, "/tasks/" + task.ID + "/comments", nil},
	} {
		status, raw = c.send(
			tc.method, tc.path, nonAdminID, "todos", tc.in,
		)
		assert.Equal(t, http.StatusNotFound, status, raw)
	}

	status, raw = c.admin(http.MethodPut, "/tasks/"+task.ID+"/done",
		body{"done": true})
	require.Equal(t, http.StatusOK, status, raw)
	var done todoshttp.Task
	require.NoError(t, json.Unmarshal([]byte(raw), &done))
	assert.True(t, done.Done)

	// A section can be added and removed through the same normal routes.
	status, raw = c.admin(http.MethodPost, "/sections", body{
		"projectId": factoryboard.ProjectID, "name": "Triage", "position": 7,
	})
	require.Equal(t, http.StatusCreated, status, raw)
	var added todoshttp.Section
	require.NoError(t, json.Unmarshal([]byte(raw), &added))
	status, _ = c.admin(http.MethodDelete, "/sections/"+added.ID, nil)
	assert.Equal(t, http.StatusNoContent, status)
}

func TestBoardHookIngest(t *testing.T) {
	c := newBoardClient(t)
	path := "/board-hooks/" + testBoardHookKey + "/" + factoryboard.HookID

	// The hook needs no user headers and creates in the Factory project.
	status, raw := c.send(http.MethodPost, path, "", "", body{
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

	status, raw = c.send(http.MethodPost, path, "", "", body{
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
		got, _ := c.send(http.MethodPost, bad, "", "", body{"title": "x"})
		if bad == "/board-hooks/wrong/"+factoryboard.HookID {
			assert.Equal(t, http.StatusUnauthorized, got, bad)
		} else {
			assert.Equal(t, http.StatusNotFound, got, bad)
		}
	}

	status, _ = c.send(http.MethodPost, path, "", "", body{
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
