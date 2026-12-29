package http_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	todoshttp "tools.xdoubleu.com/apps/todos/api/inbound/http"
)

func (c client) createWebhook(name, projectID string) todoshttp.CreatedWebhook {
	c.t.Helper()
	return want[todoshttp.CreatedWebhook](
		c, created, http.MethodPost, "/webhooks",
		body{"name": name, "projectId": projectID},
	)
}

func (c client) webhooks(query string) []todoshttp.Webhook {
	c.t.Helper()
	return want[[]todoshttp.Webhook](
		c, ok, http.MethodGet, "/webhooks"+query, nil,
	)
}

// deliver sends a webhook payload with the given Authorization header.
func (c client) deliver(hookID, authorization string, in any) (int, string) {
	c.t.Helper()
	var sent []byte
	if in != nil {
		raw, err := json.Marshal(in)
		require.NoError(c.t, err)
		sent = raw
	}
	req, err := http.NewRequest(
		http.MethodPost, c.url+"/hooks/"+hookID, bytes.NewReader(sent),
	)
	require.NoError(c.t, err)
	req.Header.Set("Content-Type", "application/json")
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(c.t, err)
	defer res.Body.Close()
	var buf bytes.Buffer
	_, err = buf.ReadFrom(res.Body)
	require.NoError(c.t, err)
	return res.StatusCode, buf.String()
}

func deliverOK(c client, hookID, token string, in body) todoshttp.Ingested {
	c.t.Helper()
	status, raw := c.deliver(hookID, "Bearer "+token, in)
	require.Equal(c.t, ok, status, raw)
	var out todoshttp.Ingested
	require.NoError(c.t, json.Unmarshal([]byte(raw), &out))
	return out
}

var tokenPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

//nolint:funlen // one flow covers the CRUD and rotation rules
func TestWebhookCRUD(t *testing.T) {
	c := newClient(t)
	project := c.newTag("projects", "Home")
	other := c.newTag("projects", "Work")

	assert.Empty(t, c.webhooks(""))

	first := c.createWebhook(" Alertmanager ", project.ID)
	assert.NotEmpty(t, first.ID)
	assert.Equal(t, project.ID, first.ProjectID)
	assert.Equal(t, "Alertmanager", first.Name)
	assert.False(t, first.CreatedAt.IsZero())
	assert.Regexp(t, tokenPattern, first.Token)

	second := c.createWebhook("CI", other.ID)
	assert.Regexp(t, tokenPattern, second.Token)
	assert.NotEqual(t, first.Token, second.Token)

	status, raw := c.send(http.MethodGet, "/webhooks", nil)
	require.Equal(t, ok, status)
	assert.NotContains(t, raw, first.Token)
	assert.NotContains(t, raw, second.Token)
	assert.NotContains(t, raw, `"token"`)
	assert.Equal(t, []todoshttp.Webhook{first.Webhook, second.Webhook},
		c.webhooks(""))
	assert.Equal(t, []todoshttp.Webhook{first.Webhook},
		c.webhooks("?projectId="+project.ID))
	assert.Equal(t, []todoshttp.Webhook{second.Webhook},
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
	assert.Equal(t, first.CreatedAt, renamed.CreatedAt)

	for _, in := range []body{
		{"name": " ", "projectId": project.ID},
		{"name": strings.Repeat("x", 101), "projectId": project.ID},
		{"name": "x", "projectId": "nope"},
		{"name": "x"},
	} {
		assert.Equal(t, refused, c.status(http.MethodPost, "/webhooks", in))
	}
	assert.Equal(t, refused, c.status(http.MethodPut, path, body{"name": ""}))
	assert.Equal(t, refused, c.status(http.MethodPut, path,
		body{"name": strings.Repeat("x", 101)}))

	theirProject := foreign(t, "projects", "name")
	assert.Equal(t, unknown, c.status(http.MethodPost, "/webhooks",
		body{"name": "x", "projectId": theirProject}))

	theirHook := foreignHook(t, theirProject, "their-token")
	for _, target := range []string{theirHook, "x",
		"00000000-0000-0000-0000-000000000001"} {
		hookPath := "/webhooks/" + target
		assert.Equal(t, unknown,
			c.status(http.MethodPut, hookPath, body{"name": "x"}))
		assert.Equal(t, unknown,
			c.status(http.MethodPost, hookPath+"/rotate", body{}))
		assert.Equal(t, unknown, c.status(http.MethodDelete, hookPath, nil))
	}

	rotated := want[todoshttp.CreatedWebhook](c, ok, http.MethodPost,
		path+"/rotate", body{})
	assert.Equal(t, renamed, rotated.Webhook)
	assert.Regexp(t, tokenPattern, rotated.Token)
	assert.NotEqual(t, first.Token, rotated.Token)

	// The old token stops working and the new one works.
	assert.Equal(t, http.StatusUnauthorized, deliverStatus(
		c, first.ID, first.Token, body{"title": "x"},
	))
	assert.Equal(t, ok, deliverStatus(
		c, first.ID, rotated.Token, body{"title": "x"},
	))

	assert.Equal(t, gone, c.status(http.MethodDelete, path, nil))
	assert.Equal(t, unknown, c.status(http.MethodDelete, path, nil))
	assert.Equal(t, []todoshttp.Webhook{second.Webhook}, c.webhooks(""))
	assert.Equal(t, http.StatusUnauthorized, deliverStatus(
		c, first.ID, rotated.Token, body{"title": "x"},
	))
}

func deliverStatus(c client, hookID, token string, in body) int {
	c.t.Helper()
	status, _ := c.deliver(hookID, "Bearer "+token, in)
	return status
}

// foreignHook adds a webhook of another user, and returns its ID.
func foreignHook(t *testing.T, projectID, token string) string {
	t.Helper()
	sum := sha256.Sum256([]byte(token))
	var id string
	require.NoError(t, testDB.QueryRow(context.Background(), `
		INSERT INTO todos.webhooks (owner_user_id, project_id, name, token_hash)
		VALUES ($1, $2, 'other', $3) RETURNING id::text`,
		otherUserID, projectID, hex.EncodeToString(sum[:]),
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

	got := deliverOK(c, hook.ID, hook.Token, body{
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

	updated := deliverOK(c, hook.ID, hook.Token, body{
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
	commented := deliverOK(c, hook.ID, hook.Token, body{
		"externalId": "alert-1",
		"comment":    "resolved",
	})
	assert.False(t, commented.Created)
	assert.Equal(t, updated.Task, commented.Task)
	require.NotNil(t, commented.Comment)
	assert.Equal(t, "resolved", commented.Comment.Body)
	assert.Len(t, c.commentsFor(got.Task.ID), 3)

	// Section by ID, clearing, unknown, and a section of another project.
	moved := deliverOK(c, hook.ID, hook.Token, body{
		"externalId": "alert-1",
		"section":    doing.ID,
	})
	assert.Equal(t, doing.ID, moved.Task.SectionID)
	cleared := deliverOK(c, hook.ID, hook.Token, body{
		"externalId": "alert-1",
		"section":    "",
	})
	assert.Empty(t, cleared.Task.SectionID)
	assert.Equal(t, doing.ID, deliverOK(c, hook.ID, hook.Token, body{
		"externalId": "alert-1", "section": "doing",
	}).Task.SectionID)
	for _, sectionValue := range []string{"missing", otherSection.ID} {
		status, raw := c.deliver(hook.ID, "Bearer "+hook.Token, body{
			"externalId": "alert-1", "title": "x", "section": sectionValue,
		})
		assert.Equal(t, refused, status, raw)
		assert.Contains(t, raw, "unknown section")
	}

	// Labels provided replace the set; empty labels clear it.
	clearedLabels := deliverOK(c, hook.ID, hook.Token, body{
		"externalId": "alert-1", "labels": []string{},
	})
	assert.Empty(t, clearedLabels.Task.LabelIDs)
	reused := deliverOK(c, hook.ID, hook.Token, body{
		"externalId": "alert-1", "labels": []string{"EXISTING"},
	})
	assert.Equal(t, []string{existing.ID}, reused.Task.LabelIDs)
	assert.Len(t, c.tags("labels"), 2)

	// Empty externalId always creates a task, with or without a comment.
	first := deliverOK(c, hook.ID, hook.Token, body{"title": "repeat"})
	second := deliverOK(c, hook.ID, hook.Token, body{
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
		status, raw := c.deliver(hook.ID, "Bearer "+hook.Token, in)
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
	created := deliverOK(c, hook.ID, hook.Token, body{
		"externalId": "shared", "title": "mine",
	})

	// Wrong, missing, malformed and unknown-hook tokens are all 401.
	assert.Equal(t, http.StatusUnauthorized, deliverStatus(
		c, hook.ID, "wrong", body{"title": "x"},
	))
	assert.Equal(t, http.StatusUnauthorized, deliverStatus(
		c, hook.ID, hook.Token+"x", body{"title": "x"},
	))
	assert.Equal(t, http.StatusUnauthorized, deliverStatus(
		c, "x", hook.Token, body{"title": "x"},
	))
	assert.Equal(t, http.StatusUnauthorized, deliverStatus(
		c, "00000000-0000-0000-0000-000000000001", hook.Token, body{"title": "x"},
	))
	for _, authorization := range []string{
		"", "Bearer ", "Bearer", "Token " + hook.Token, hook.Token,
	} {
		status, raw := c.deliver(hook.ID, authorization, body{"title": "x"})
		assert.Equal(t, http.StatusUnauthorized, status, raw)
		assert.Contains(t, raw, "invalid webhook token")
	}

	theirProject := foreign(t, "projects", "name")
	theirToken := "foreign-secret"
	theirHook := foreignHook(t, theirProject, theirToken)
	// Tokens can't cross hooks.
	assert.Equal(t, http.StatusUnauthorized, deliverStatus(
		c, theirHook, hook.Token, body{"title": "x"},
	))
	assert.Equal(t, http.StatusUnauthorized, deliverStatus(
		c, hook.ID, theirToken, body{"title": "x"},
	))
	// The other user's hook creates in their project only, without duplicating
	// or touching this user's task with the same externalId.
	theirs := deliverOK(c, theirHook, theirToken, body{
		"externalId": "shared", "title": "theirs", "comment": "other",
	})
	assert.True(t, theirs.Created)
	assert.Equal(t, theirProject, theirs.Task.ProjectID)
	assert.NotEqual(t, created.Task.ID, theirs.Task.ID)
	assert.Equal(t, []string{created.Task.ID}, c.list(""))
	assert.Len(t, c.commentsFor(created.Task.ID), 0)
	assert.Equal(t, unknown,
		c.status(http.MethodGet, "/tasks/"+theirs.Task.ID+"/comments", nil))
	var theirComments int
	require.NoError(t, testDB.QueryRow(context.Background(),
		"SELECT count(*) FROM todos.comments WHERE task_id = $1",
		theirs.Task.ID).Scan(&theirComments))
	assert.Equal(t, 1, theirComments)

	// A hook only creates in its own project; sections elsewhere are unknown.
	section := c.newSection(otherProject.ID, "Elsewhere", 0)
	status, _ := c.deliver(hook.ID, "Bearer "+hook.Token, body{
		"title": "x", "section": section.ID,
	})
	assert.Equal(t, refused, status)

	// A payload can't touch another project's tasks through externalId.
	foreignTask := foreign(t, "tasks", "title")
	other := deliverOK(c, hook.ID, hook.Token, body{
		"externalId": "shared", "title": "mine updated",
	})
	assert.False(t, other.Created)
	assert.Equal(t, created.Task.ID, other.Task.ID)
	var foreignTitle string
	require.NoError(t, testDB.QueryRow(context.Background(),
		"SELECT title FROM todos.tasks WHERE id = $1", foreignTask).
		Scan(&foreignTitle))
	assert.Equal(t, "x", foreignTitle)

	// Deleting the webhook leaves its tasks and rejects its token.
	assert.Equal(t, gone,
		c.status(http.MethodDelete, "/webhooks/"+hook.ID, nil))
	assert.Equal(t, http.StatusUnauthorized, deliverStatus(
		c, hook.ID, hook.Token, body{"title": "x"},
	))
	assert.Equal(t, created.Task.ID, c.task(created.Task.ID).ID)
}
