package http_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	todoshttp "tools.xdoubleu.com/apps/todos/api/inbound/http"
)

const quick = "/quick-add"

func TestQuickAddReadsShortcuts(t *testing.T) {
	c := newClient(t)
	task := want[todoshttp.Task](c, created, http.MethodPost, quick, body{
		"text":  "Water plants #Garden @green p2 !2026-06-01 every thursday",
		"today": "2026-05-08",
	})
	assert.Equal(t, "Water plants", task.Title)
	assert.Equal(t, 3, task.Priority)
	assert.Equal(t, "2026-05-14", written(t, task.DueDate))
	assert.Equal(t, "2026-06-01", written(t, task.Deadline))
	assert.Equal(t, "every thursday", task.Recur)

	projects, labels := c.tags("projects"), c.tags("labels")
	assert.Equal(t, []todoshttp.Tag{
		{ID: task.ProjectID, Name: "Garden", Color: "", Locked: true},
	}, projects)
	assert.Equal(t, refused,
		c.status(http.MethodDelete, "/projects/"+task.ProjectID, nil))
	assert.Equal(t, []string{labels[0].ID}, task.LabelIDs)

	// The project and label are there now, whatever their case.
	again := want[todoshttp.Task](
		c, created, http.MethodPost, quick, body{"text": "Prune #garden @GREEN"},
	)
	assert.Equal(t, task.ProjectID, again.ProjectID)
	assert.Equal(t, task.LabelIDs, again.LabelIDs)
}

func TestQuickAddWithTheSameIDAddsOnce(t *testing.T) {
	c := newClient(t)
	id := uuid.NewString()
	for range 2 {
		c.send(http.MethodPost, quick, body{"text": "Buy milk", "id": id})
	}
	assert.Equal(t, []string{id}, c.list(""))
}

func TestWrongQuickAddsLeaveNothingBehind(t *testing.T) {
	c := newClient(t)
	for _, in := range []body{
		{"text": "#inbox @x p1"},
		{"text": "x #inbox", "today": "soon"},
		{"text": "x #inbox", "id": "nope"},
	} {
		assert.Equal(t, refused, c.status(http.MethodPost, quick, in))
	}
	assert.Empty(t, c.tags("projects"))
	assert.Empty(t, c.list(""))
}

func TestAPreviewStoresNothing(t *testing.T) {
	c := newClient(t)
	parsed := want[todoshttp.Parsed](c, ok, http.MethodPost, quick+"/preview", body{
		"text":  "Call mum #family @phone p1 !friday every 2 days",
		"today": "2026-05-08",
	})
	assert.Equal(t, "Call mum", parsed.Title)
	assert.Equal(t, "family", parsed.Project)
	assert.Equal(t, []string{"phone"}, parsed.Labels)
	assert.Equal(t, 4, parsed.Priority)
	assert.Equal(t, "2026-05-10", written(t, parsed.DueDate))
	assert.Equal(t, "2026-05-15", written(t, parsed.Deadline))
	assert.Equal(t, "every 2 days", parsed.Recur)

	assert.Empty(t, c.tags("projects"))
	assert.Equal(t, refused, c.status(
		http.MethodPost, quick+"/preview", body{"text": "x", "today": "x"},
	))
}
