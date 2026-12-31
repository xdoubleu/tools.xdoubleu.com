package http_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	todoshttp "tools.xdoubleu.com/apps/todos/api/inbound/http"
)

func TestTaskFromStartToEnd(t *testing.T) {
	c := newClient(t)
	project := c.newTag("projects", "Home")
	label := c.newTag("labels", "errand")

	task := c.create(body{
		"title": "  Buy milk ", "description": "2 litres", "projectId": project.ID,
		"dueDate": day(0), "deadline": day(2), "recur": "every 3 days",
		"priority": 3, "labelIds": []string{label.ID, label.ID},
	})
	assert.Equal(t, "Buy milk", task.Title)
	assert.Equal(t, "2 litres", task.Description)
	assert.Equal(t, project.ID, task.ProjectID)
	assert.Equal(t, day(0), written(t, task.DueDate))
	assert.Equal(t, day(2), written(t, task.Deadline))
	assert.Equal(t, "every 3 days", task.Recur)
	assert.Equal(t, 3, task.Priority)
	assert.Equal(t, []string{label.ID}, task.LabelIDs)
	assert.Equal(t, task, c.task(task.ID))

	// What is left out is emptied.
	path := "/tasks/" + task.ID
	changed := want[todoshttp.Task](
		c, ok, http.MethodPut, path, body{"title": "Buy oat milk"},
	)
	assert.Equal(t, "Buy oat milk", changed.Title)
	assert.Empty(t, changed.ProjectID)
	assert.Nil(t, changed.DueDate)
	assert.Nil(t, changed.Deadline)
	assert.Empty(t, changed.Recur)
	assert.Empty(t, changed.LabelIDs)

	assert.True(t, c.setDone(task.ID, true).Done)
	assert.False(t, c.setDone(task.ID, false).Done)

	assert.Equal(t, gone, c.status(http.MethodDelete, path, nil))
	assert.Equal(t, unknown, c.status(http.MethodGet, path, nil))
}

func TestAnEmptyTaskHasListsNotNull(t *testing.T) {
	c := newClient(t)
	_, raw := c.send(http.MethodPost, "/tasks", body{"title": "x"})
	assert.Contains(t, raw, `"labelIds":[]`)
	assert.Contains(t, raw, `"subtasks":[]`)
	assert.NotContains(t, raw, "dueDate")
}

func TestTheSameIDAddsATaskOnce(t *testing.T) {
	c := newClient(t)
	id := uuid.NewString()
	for range 2 {
		assert.Equal(t, id, c.create(body{"title": "once", "id": id}).ID)
	}
	assert.Equal(t, []string{id}, c.list(""))
}

func TestLists(t *testing.T) {
	c := newClient(t)
	project := c.newTag("projects", "Work")
	label := c.newTag("labels", "urgent")

	inbox := c.create(body{"title": "inbox"}).ID
	overdue := c.create(body{
		"title": "overdue", "projectId": project.ID, "dueDate": day(-2),
	}).ID
	today := c.create(body{
		"title": "today", "dueDate": day(0), "priority": 4,
		"labelIds": []string{label.ID},
	}).ID
	later := c.create(body{"title": "later", "dueDate": day(3)}).ID
	recurring := c.create(body{"title": "recurring", "recur": "every day"}).ID
	finished := c.create(body{"title": "finished"}).ID
	c.setDone(finished, true)

	for query, ids := range map[string][]string{
		"":                               {today, overdue, later, inbox, recurring},
		"?view=open":                     {today, overdue, later, inbox, recurring},
		"?view=inbox":                    {today, later, inbox, recurring},
		"?view=today":                    {today, overdue, recurring},
		"?view=upcoming":                 {later},
		"?view=done":                     {finished},
		"?projectId=" + project.ID:       {overdue},
		"?labelId=" + label.ID:           {today},
		"?view=today&today=" + day(3):    {today, overdue, later, recurring},
		"?view=upcoming&today=" + day(3): {},
	} {
		assert.Equal(t, ids, c.list(query), query)
	}

	for _, query := range []string{
		"?view=nope", "?projectId=x", "?labelId=x", "?today=x",
	} {
		assert.Equal(t, refused, c.status(http.MethodGet, "/tasks"+query, nil), query)
	}
}

func TestARepeatingTaskComesBackOnce(t *testing.T) {
	c := newClient(t)
	first := c.create(body{"title": "Bins", "recur": "every 7 days", "priority": 2})
	for range 2 {
		c.setDone(first.ID, true)
	}
	open := c.list("")
	require.Len(t, open, 1)
	next := c.task(open[0])
	assert.NotEqual(t, first.ID, next.ID)
	assert.Equal(t, day(7), written(t, next.DueDate))
	assert.Equal(t, "every 7 days", next.Recur)
	assert.Equal(t, 2, next.Priority)
}

func TestWrongTasksAreRefused(t *testing.T) {
	c := newClient(t)
	for name, in := range map[string]body{
		"empty title":      {"title": "  "},
		"no title":         {},
		"long title":       {"title": strings.Repeat("x", 501)},
		"long description": {"title": "x", "description": strings.Repeat("x", 10001)},
		"high priority":    {"title": "x", "priority": 5},
		"low priority":     {"title": "x", "priority": -1},
		"project ID":       {"title": "x", "projectId": "nope"},
		"label ID":         {"title": "x", "labelIds": []string{"nope"}},
		"due date":         {"title": "x", "dueDate": "tomorrow"},
		"deadline":         {"title": "x", "deadline": "soon"},
		"recur":            {"title": "x", "recur": "sometimes"},
		"own ID":           {"title": "x", "id": "nope"},
	} {
		status, raw := c.send(http.MethodPost, "/tasks", in)
		assert.Equal(t, refused, status, "%s: %s", name, raw)
	}
	assert.Empty(t, c.list(""))
}

func TestWhatIsNotYoursDoesNotExist(t *testing.T) {
	c := newClient(t)
	theirs := map[string]string{
		"tasks":    foreign(t, "tasks", "title"),
		"projects": foreign(t, "projects", "name"),
		"labels":   foreign(t, "labels", "name"),
	}
	mine := c.create(body{"title": "mine"}).ID

	for _, id := range []string{theirs["tasks"], uuid.NewString(), "x"} {
		path := "/tasks/" + id
		assert.Equal(t, unknown, c.status(http.MethodGet, path, nil))
		assert.Equal(t, unknown, c.status(http.MethodPut, path, body{"title": "x"}))
		assert.Equal(t, unknown, c.status(http.MethodDelete, path, nil))
		assert.Equal(t, unknown,
			c.status(http.MethodPut, path+"/done", body{"done": true}))
		assert.Equal(t, unknown,
			c.status(http.MethodPost, path+"/subtasks", body{"title": "x"}))
	}
	for _, in := range []body{
		{"title": "x", "projectId": theirs["projects"]},
		{"title": "x", "labelIds": []string{theirs["labels"]}},
		{"title": "x", "id": theirs["tasks"]},
	} {
		assert.Equal(t, unknown, c.status(http.MethodPost, "/tasks", in))
	}
	for _, kind := range []string{"projects", "labels"} {
		for _, id := range []string{theirs[kind], "x"} {
			path := "/" + kind + "/" + id
			assert.Equal(t, unknown, c.status(http.MethodPut, path, body{"name": "x"}))
			assert.Equal(t, unknown, c.status(http.MethodDelete, path, nil))
		}
		assert.Empty(t, c.tags(kind))
	}
	assert.Equal(t, []string{mine}, c.list(""))
}

func TestSubtasks(t *testing.T) {
	c := newClient(t)
	task := c.create(body{"title": "parent"})
	add := "/tasks/" + task.ID + "/subtasks"
	id := uuid.NewString()
	for range 2 {
		step := want[todoshttp.Subtask](
			c, created, http.MethodPost, add, body{"title": "step", "id": id},
		)
		assert.Equal(t, todoshttp.Subtask{ID: id, Title: "step", Done: false}, step)
	}

	path := "/subtasks/" + id
	changed := want[todoshttp.Subtask](
		c, ok, http.MethodPut, path, body{"title": "renamed", "done": true},
	)
	assert.True(t, changed.Done)
	assert.Equal(t, []todoshttp.Subtask{changed}, c.task(task.ID).Subtasks)

	assert.Equal(t, refused, c.status(http.MethodPost, add, body{"title": " "}))
	assert.Equal(t, refused,
		c.status(http.MethodPut, path, body{"title": "", "done": true}))
	assert.Equal(t, unknown,
		c.status(http.MethodPut, "/subtasks/x", body{"title": "x", "done": true}))

	assert.Equal(t, gone, c.status(http.MethodDelete, path, nil))
	assert.Equal(t, unknown, c.status(http.MethodDelete, path, nil))
}
