package http_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	todoshttp "tools.xdoubleu.com/apps/todos/api/inbound/http"
	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
)

func TestComments(t *testing.T) {
	c := newClient(t)
	task := c.create(body{"title": "Talk"})
	path := "/tasks/" + task.ID + "/comments"

	assert.Empty(t, want[[]todoshttp.Comment](c, ok, http.MethodGet, path, nil))

	first := want[todoshttp.Comment](c, created, http.MethodPost, path,
		body{"body": "  hello "})
	assert.NotEmpty(t, first.ID)
	assert.Equal(t, todostest.UserID, first.Author)
	assert.Equal(t, "hello", first.Body)
	assert.False(t, first.CreatedAt.IsZero())

	second := want[todoshttp.Comment](c, created, http.MethodPost, path,
		body{"body": "again"})
	comments := want[[]todoshttp.Comment](c, ok, http.MethodGet, path, nil)
	assert.Equal(t, []todoshttp.Comment{first, second}, comments)

	for _, in := range []body{
		{"body": " "},
		{"body": ""},
		{"body": strings.Repeat("x", 10001)},
	} {
		assert.Equal(t, refused, c.status(http.MethodPost, path, in))
	}

	theirTask := foreign(t, "tasks", "title")
	for _, target := range []string{
		theirTask, "x", "00000000-0000-0000-0000-000000000001",
	} {
		otherPath := "/tasks/" + target + "/comments"
		assert.Equal(t, unknown,
			c.status(http.MethodGet, otherPath, nil))
		assert.Equal(t, unknown,
			c.status(http.MethodPost, otherPath, body{"body": "x"}))
	}

	assert.Equal(t, gone,
		c.status(http.MethodDelete, "/tasks/"+task.ID, nil))
	assert.Equal(t, unknown, c.status(http.MethodGet, path, nil))
}

func TestTasksHaveStableNumbers(t *testing.T) {
	c := newClient(t)
	first := c.create(body{"title": "first"})
	second := c.create(body{"title": "second"})
	assert.Positive(t, first.Number)
	assert.Greater(t, second.Number, first.Number)

	changed := want[todoshttp.Task](c, ok, http.MethodPut, "/tasks/"+first.ID,
		body{"title": "renamed"})
	assert.Equal(t, first.Number, changed.Number)
	assert.Equal(t, first.Number, c.task(first.ID).Number)

	again := c.create(body{"title": "first", "id": first.ID})
	assert.Equal(t, first.ID, again.ID)
	assert.Equal(t, first.Number, again.Number)
	require.Len(t, c.list(""), 2)
}
