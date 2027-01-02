package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	todos "tools.xdoubleu.com/apps/todos/api"
	todoshttp "tools.xdoubleu.com/apps/todos/api/inbound/http"
	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
	"tools.xdoubleu.com/common/api/access"
	"tools.xdoubleu.com/common/api/gate"
	"tools.xdoubleu.com/common/api/kit/logging"
	"tools.xdoubleu.com/common/api/service"
)

func (c client) startWebhook(name, projectID string) todoshttp.StartedWebhook {
	c.t.Helper()
	return want[todoshttp.StartedWebhook](
		c, ok, http.MethodPost, "/webhooks/start",
		body{"name": name, "projectId": projectID},
	)
}

func (c client) createWebhook(name, projectID string) todoshttp.FinishedWebhook {
	c.t.Helper()
	started := c.startWebhook(name, projectID)
	at, err := url.Parse(started.URL)
	require.NoError(c.t, err)
	state := at.Query().Get("state")
	require.NotEmpty(c.t, state)
	return want[todoshttp.FinishedWebhook](
		c, ok, http.MethodPost, "/webhooks/finish",
		body{"state": state, "code": "good"},
	)
}

func (c client) webhooks(query string) []todoshttp.Webhook {
	c.t.Helper()
	return want[[]todoshttp.Webhook](
		c, ok, http.MethodGet, "/webhooks"+query, nil,
	)
}

// deliver sends a webhook payload to the ingest route.
func (c client) deliver(hookID string, in any) (int, string) {
	c.t.Helper()
	var sent []byte
	if in != nil {
		raw, err := json.Marshal(in)
		require.NoError(c.t, err)
		sent = raw
	}
	req, err := http.NewRequest(
		http.MethodPost, c.url+"/webhooks/"+hookID, bytes.NewReader(sent),
	)
	require.NoError(c.t, err)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	require.NoError(c.t, err)
	defer res.Body.Close()
	var buf bytes.Buffer
	_, err = buf.ReadFrom(res.Body)
	require.NoError(c.t, err)
	return res.StatusCode, buf.String()
}

func deliverOK(c client, hookID string, in body) todoshttp.Ingested {
	c.t.Helper()
	status, raw := c.deliver(hookID, in)
	require.Equal(c.t, ok, status, raw)
	var out todoshttp.Ingested
	require.NoError(c.t, json.Unmarshal([]byte(raw), &out))
	return out
}

//nolint:funlen // one flow covers the CRUD and sign-in rules
func TestWebhookCRUD(t *testing.T) {
	c := newClient(t)
	project := c.newTag("projects", "Home")
	other := c.newTag("projects", "Work")

	assert.Empty(t, c.webhooks(""))

	started := c.startWebhook(" Alertmanager ", project.ID)
	at, err := url.Parse(started.URL)
	require.NoError(t, err)
	assert.Equal(t, "id.example", at.Host)
	assert.Equal(t, "/authorize", at.Path)
	query := at.Query()
	assert.Equal(t, "todos-hooks", query.Get("client_id"))
	assert.Equal(t, "https://todos.xdoubleu.com/hooks/callback",
		query.Get("redirect_uri"))
	assert.Equal(t, "openid groups", query.Get("scope"))
	assert.Equal(t, "S256", query.Get("code_challenge_method"))
	assert.NotEmpty(t, query.Get("code_challenge"))
	state := query.Get("state")
	require.NotEmpty(t, state)

	first := want[todoshttp.FinishedWebhook](c, ok, http.MethodPost,
		"/webhooks/finish", body{"state": state, "code": "good"})
	assert.NotEmpty(t, first.ID)
	assert.Equal(t, project.ID, first.ProjectID)
	assert.Equal(t, "/webhooks/key-good/"+first.ID, first.Path)

	// The answer works once.
	assert.Equal(t, refused, c.status(http.MethodPost, "/webhooks/finish",
		body{"state": state, "code": "good"}))
	assert.Equal(t, refused, c.status(http.MethodPost, "/webhooks/finish",
		body{"state": "unknown", "code": "good"}))
	assert.Equal(t, refused, c.status(http.MethodPost, "/webhooks/finish",
		body{"state": state, "code": "bad"}))

	second := c.createWebhook("CI", other.ID)
	assert.NotEqual(t, first.ID, second.ID)

	status, raw := c.send(http.MethodGet, "/webhooks", nil)
	require.Equal(t, ok, status)
	assert.NotContains(t, raw, `"token"`)
	assert.NotContains(t, raw, `"path"`)
	assert.NotContains(t, raw, "key-good")
	hooks := c.webhooks("")
	require.Len(t, hooks, 2)
	assert.Equal(t, first.ID, hooks[0].ID)
	assert.Equal(t, project.ID, hooks[0].ProjectID)
	assert.Equal(t, "Alertmanager", hooks[0].Name)
	assert.False(t, hooks[0].CreatedAt.IsZero())
	assert.Equal(t, second.ID, hooks[1].ID)
	assert.Equal(t, []todoshttp.Webhook{hooks[0]},
		c.webhooks("?projectId="+project.ID))
	assert.Equal(t, []todoshttp.Webhook{hooks[1]},
		c.webhooks("?projectId="+other.ID))
	assert.Equal(t, refused,
		c.status(http.MethodGet, "/webhooks?projectId=x", nil))

	path := "/webhooks/" + first.ID
	status, raw = c.send(http.MethodPut, path, body{"name": "Alerts"})
	require.Equal(t, ok, status)
	assert.NotContains(t, raw, `"token"`)
	renamed := want[todoshttp.Webhook](c, ok, http.MethodPut, path,
		body{"name": "Alerts"})
	assert.Equal(t, first.ID, renamed.ID)
	assert.Equal(t, project.ID, renamed.ProjectID)
	assert.Equal(t, "Alerts", renamed.Name)
	assert.Equal(t, hooks[0].CreatedAt, renamed.CreatedAt)

	for _, in := range []body{
		{"name": " ", "projectId": project.ID},
		{"name": strings.Repeat("x", 101), "projectId": project.ID},
		{"name": "x", "projectId": "nope"},
		{"name": "x"},
	} {
		assert.Equal(t, refused, c.status(http.MethodPost, "/webhooks/start", in))
	}
	assert.Equal(t, unknown, c.status(http.MethodPost, "/webhooks/start",
		body{"name": "x", "projectId": "00000000-0000-0000-0000-000000000001"}))
	assert.Equal(t, refused, c.status(http.MethodPut, path, body{"name": ""}))
	assert.Equal(t, refused, c.status(http.MethodPut, path,
		body{"name": strings.Repeat("x", 101)}))

	theirProject := foreign(t, "projects", "name")
	assert.Equal(t, unknown, c.status(http.MethodPost, "/webhooks/start",
		body{"name": "x", "projectId": theirProject}))

	theirHook := foreignHook(t, theirProject)
	for _, target := range []string{theirHook, "x",
		"00000000-0000-0000-0000-000000000001"} {
		hookPath := "/webhooks/" + target
		assert.Equal(t, unknown,
			c.status(http.MethodPut, hookPath, body{"name": "x"}))
		assert.Equal(t, unknown, c.status(http.MethodDelete, hookPath, nil))
	}

	assert.Equal(t, gone, c.status(http.MethodDelete, path, nil))
	assert.Equal(t, unknown, c.status(http.MethodDelete, path, nil))
	assert.Equal(t, []todoshttp.Webhook{hooks[1]}, c.webhooks(""))
	status, _ = c.deliver(first.ID, body{"title": "x"})
	assert.Equal(t, unknown, status)

	// The hook keeps the name of the hook that made it, and is listed.
	status, _ = c.deliver(second.ID, body{"title": "x"})
	assert.Equal(t, ok, status)
}

// foreignHook adds a webhook of another user, and returns its ID.
func foreignHook(t *testing.T, projectID string) string {
	t.Helper()
	var id string
	require.NoError(t, testDB.QueryRow(context.Background(), `
		INSERT INTO todos.webhooks (owner_user_id, project_id, name)
		VALUES ($1, $2, 'other') RETURNING id::text`,
		otherUserID, projectID,
	).Scan(&id))
	t.Cleanup(func() {
		_, err := testDB.Exec(context.Background(),
			"DELETE FROM todos.webhooks WHERE owner_user_id = $1", otherUserID)
		require.NoError(t, err)
	})
	return id
}

//nolint:funlen // one flow covers creating and updating a task from deliveries
func TestWebhookIngestCreateAndUpdate(t *testing.T) {
	c := newClient(t)
	project := c.newTag("projects", "Ops")
	other := c.newTag("projects", "Other")
	section := c.newSection(project.ID, "Todo", 0)
	doing := c.newSection(project.ID, "Doing", 1)
	otherSection := c.newSection(other.ID, "Elsewhere", 0)
	existing := c.newTag("labels", "existing")
	hook := c.createWebhook("Alertmanager", project.ID)

	got := deliverOK(c, hook.ID, body{
		"externalId":  "alert-1",
		"title":       "Disk full",
		"description": "root at 95%",
		"section":     "todo",
		"labels":      []string{"Critical", "existing"},
		"priority":    3,
		"comment":     " firing ",
	})
	require.True(t, got.Created)
	assert.NotEmpty(t, got.Task.Number)
	assert.Equal(t, "Disk full", got.Task.Title)
	assert.Equal(t, "root at 95%", got.Task.Description)
	assert.Equal(t, project.ID, got.Task.ProjectID)
	assert.Equal(t, section.ID, got.Task.SectionID)
	assert.Equal(t, 3, got.Task.Priority)
	require.NotNil(t, got.Comment)
	assert.Equal(t, "Alertmanager", got.Comment.Author)
	assert.Equal(t, "firing", got.Comment.Body)
	firstComments := c.commentsFor(got.Task.ID)
	require.Len(t, firstComments, 1)
	assert.Equal(t, "firing", firstComments[0].Body)
	assert.Equal(t, "Alertmanager", firstComments[0].Author)

	labels := c.tags("labels")
	require.Len(t, labels, 2)
	criticalID := ""
	for _, label := range labels {
		if label.Name == "Critical" {
			criticalID = label.ID
		}
	}
	require.NotEmpty(t, criticalID)
	assert.ElementsMatch(t, []string{criticalID, existing.ID}, got.Task.LabelIDs)

	// Give the task dates and a recurrence that deliveries must preserve.
	seeded := want[todoshttp.Task](c, ok, http.MethodPut, "/tasks/"+got.Task.ID,
		body{
			"title": "Disk full", "description": "root at 95%",
			"projectId": project.ID, "sectionId": section.ID,
			"dueDate": day(1), "deadline": day(5), "recur": "every thursday",
			"priority": 3, "labelIds": []string{existing.ID},
		})
	require.Equal(t, "every thursday", seeded.Recur)

	updated := deliverOK(c, hook.ID, body{
		"externalId":  "alert-1",
		"description": "root at 99%",
		"labels":      []string{"Critical"},
		"priority":    4,
		"comment":     "still firing",
	})
	assert.False(t, updated.Created)
	assert.Equal(t, got.Task.ID, updated.Task.ID)
	assert.Equal(t, "Disk full", updated.Task.Title)
	assert.Equal(t, "root at 99%", updated.Task.Description)
	assert.Equal(t, section.ID, updated.Task.SectionID)
	assert.Equal(t, 4, updated.Task.Priority)
	assert.Equal(t, written(t, seeded.DueDate), written(t, updated.Task.DueDate))
	assert.Equal(t, written(t, seeded.Deadline), written(t, updated.Task.Deadline))
	assert.Equal(t, "every thursday", updated.Task.Recur)
	assert.Equal(t, []string{criticalID}, updated.Task.LabelIDs)
	require.NotNil(t, updated.Comment)
	assert.Equal(t, "Alertmanager", updated.Comment.Author)
	assert.Len(t, c.commentsFor(got.Task.ID), 2)
	assert.Equal(t, []string{got.Task.ID}, c.list(""))

	// A comment-only delivery keeps every task field, including dates.
	commented := deliverOK(c, hook.ID, body{
		"externalId": "alert-1",
		"comment":    "resolved",
	})
	assert.False(t, commented.Created)
	assert.Equal(t, updated.Task, commented.Task)
	require.NotNil(t, commented.Comment)
	assert.Equal(t, "resolved", commented.Comment.Body)
	assert.Len(t, c.commentsFor(got.Task.ID), 3)

	// Section by ID, clearing, unknown, and a section of another project.
	moved := deliverOK(c, hook.ID, body{
		"externalId": "alert-1",
		"section":    doing.ID,
	})
	assert.Equal(t, doing.ID, moved.Task.SectionID)
	cleared := deliverOK(c, hook.ID, body{
		"externalId": "alert-1",
		"section":    "",
	})
	assert.Empty(t, cleared.Task.SectionID)
	assert.Equal(t, doing.ID, deliverOK(c, hook.ID, body{
		"externalId": "alert-1", "section": "doing",
	}).Task.SectionID)
	for _, sectionValue := range []string{"missing", otherSection.ID} {
		status, raw := c.deliver(hook.ID, body{
			"externalId": "alert-1", "title": "x", "section": sectionValue,
		})
		assert.Equal(t, refused, status, raw)
		assert.Contains(t, raw, "unknown section")
	}

	// Labels provided replace the set; empty labels clear it.
	clearedLabels := deliverOK(c, hook.ID, body{
		"externalId": "alert-1", "labels": []string{},
	})
	assert.Empty(t, clearedLabels.Task.LabelIDs)
	reused := deliverOK(c, hook.ID, body{
		"externalId": "alert-1", "labels": []string{"EXISTING"},
	})
	assert.Equal(t, []string{existing.ID}, reused.Task.LabelIDs)
	assert.Len(t, c.tags("labels"), 2)

	// Empty externalId always creates a task, with or without a comment.
	first := deliverOK(c, hook.ID, body{"title": "repeat"})
	second := deliverOK(c, hook.ID, body{
		"title": "repeat", "comment": "note",
	})
	assert.True(t, first.Created)
	assert.True(t, second.Created)
	assert.NotEqual(t, first.Task.ID, second.Task.ID)
	assert.Nil(t, first.Comment)
	require.NotNil(t, second.Comment)
	assert.Equal(t, project.ID, first.Task.ProjectID)
	assert.Len(t, c.commentsFor(second.Task.ID), 1)

	// Rejections leave the task and labels untouched.
	before := len(c.list(""))
	labelCount := len(c.tags("labels"))
	for name, in := range map[string]body{
		"no title":           {"externalId": "new-alert"},
		"empty title":        {"title": " "},
		"empty update title": {"externalId": "alert-1", "title": " "},
		"bad priority":       {"title": "x", "priority": 5},
		"negative priority":  {"title": "x", "priority": -1},
		"long external":      {"title": "x", "externalId": strings.Repeat("e", 201)},
		"long description": {
			"title": "x", "description": strings.Repeat("d", 10001),
		},
		"long comment": {"title": "x", "comment": strings.Repeat("c", 10001)},
		"too many labels": {
			"title": "x", "labels": make([]string, 51),
		},
		"blank label": {"title": "x", "labels": []string{" "}},
		"long label": {
			"title": "x", "labels": []string{strings.Repeat("l", 101)},
		},
	} {
		status, raw := c.deliver(hook.ID, in)
		assert.Equal(t, refused, status, "%s: %s", name, raw)
	}
	assert.Equal(t, before, len(c.list("")))
	assert.Equal(t, labelCount, len(c.tags("labels")))
}

// commentsFor lists a task's comments through the HTTP API.
func (c client) commentsFor(taskID string) []todoshttp.Comment {
	c.t.Helper()
	return want[[]todoshttp.Comment](
		c, ok, http.MethodGet, "/tasks/"+taskID+"/comments", nil,
	)
}

func TestWebhookIngestAuthAndIsolation(t *testing.T) {
	c := newClient(t)
	project := c.newTag("projects", "Ops")
	otherProject := c.newTag("projects", "Other")
	hook := c.createWebhook("Alerts", project.ID)
	created := deliverOK(c, hook.ID, body{
		"externalId": "shared", "title": "mine",
	})

	// Unknown, malformed and other people's hooks are not found.
	for _, id := range []string{
		"x", "00000000-0000-0000-0000-000000000001",
	} {
		status, _ := c.deliver(id, body{"title": "x"})
		assert.Equal(t, unknown, status)
	}
	theirProject := foreign(t, "projects", "name")
	theirHook := foreignHook(t, theirProject)
	status, _ := c.deliver(theirHook, body{"title": "x"})
	assert.Equal(t, unknown, status)

	// A hook only creates in its own project; sections elsewhere are unknown.
	section := c.newSection(otherProject.ID, "Elsewhere", 0)
	status, _ = c.deliver(hook.ID, body{
		"title": "x", "section": section.ID,
	})
	assert.Equal(t, refused, status)

	// A payload can't touch another project's tasks through externalId.
	foreignTask := foreign(t, "tasks", "title")
	other := deliverOK(c, hook.ID, body{
		"externalId": "shared", "title": "mine updated",
	})
	assert.False(t, other.Created)
	assert.Equal(t, created.Task.ID, other.Task.ID)
	var foreignTitle string
	require.NoError(t, testDB.QueryRow(context.Background(),
		"SELECT title FROM todos.tasks WHERE id = $1", foreignTask).
		Scan(&foreignTitle))
	assert.Equal(t, "x", foreignTitle)

	// Deleting the webhook leaves its tasks and makes its URL not found.
	assert.Equal(t, gone,
		c.status(http.MethodDelete, "/webhooks/"+hook.ID, nil))
	status, _ = c.deliver(hook.ID, body{"title": "x"})
	assert.Equal(t, unknown, status)
	assert.Equal(t, created.Task.ID, c.task(created.Task.ID).ID)
}

// The ingest route runs behind a signed-in gate and trusts the gateway's
// X-User-Id header, checking that the hook belongs to that person.
func TestWebhookIngestTrustsGatewayUser(t *testing.T) {
	c := newClient(t)
	project := c.newTag("projects", "Ops")
	hook := c.createWebhook("Alerts", project.ID)
	mux := http.NewServeMux()
	todos.Standalone{Todos: testApp}.Routes("todos", gate.New(
		mux, logging.NewNopLogger(), service.Visitor{}, access.Of("todos"),
	))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	send := func(userID string) int {
		req, err := http.NewRequest(http.MethodPost, ts.URL+"/webhooks/"+hook.ID,
			strings.NewReader(`{"title":"from hook"}`))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		if userID != "" {
			req.Header.Set("X-User-Id", userID)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		return res.StatusCode
	}
	assert.Equal(t, http.StatusUnauthorized, send(""))
	assert.Equal(t, unknown, send(otherUserID))
	assert.Equal(t, ok, send(todostest.UserID))
}
