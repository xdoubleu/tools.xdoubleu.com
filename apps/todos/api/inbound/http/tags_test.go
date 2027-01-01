package http_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	todoshttp "tools.xdoubleu.com/apps/todos/api/inbound/http"
)

func TestProjectsAndLabels(t *testing.T) {
	for _, kind := range []string{"projects", "labels"} {
		t.Run(kind, func(t *testing.T) {
			c := newClient(t)
			id := uuid.NewString()
			b := want[todoshttp.Tag](c, created, http.MethodPost, "/"+kind,
				body{"name": " b ", "color": "red", "id": id})
			assert.Equal(t, todoshttp.Tag{
				ID: id, Name: "b", Color: "red", Locked: false,
			}, b)
			a := c.newTag(kind, "A")
			assert.Equal(t, []todoshttp.Tag{a, b}, c.tags(kind))

			path := "/" + kind + "/" + id
			renamed := want[todoshttp.Tag](
				c, ok, http.MethodPut, path, body{"name": "c", "color": "blue"},
			)
			assert.Equal(t, todoshttp.Tag{
				ID: id, Name: "c", Color: "blue", Locked: false,
			}, renamed)

			for _, in := range []body{
				{"name": " "},
				{"name": strings.Repeat("x", 101)},
				{"name": "x", "color": strings.Repeat("x", 33)},
			} {
				assert.Equal(t, refused, c.status(http.MethodPost, "/"+kind, in))
				assert.Equal(t, refused, c.status(http.MethodPut, path, in))
			}
			assert.Equal(t, gone, c.status(http.MethodDelete, path, nil))
			assert.Equal(t, []todoshttp.Tag{a}, c.tags(kind))
		})
	}
}

func TestALabelNameIsUsedOnce(t *testing.T) {
	c := newClient(t)
	c.newTag("labels", "Home")
	assert.Equal(t, conflict,
		c.status(http.MethodPost, "/labels", body{"name": "home"}))
}

func TestATaskOutlivesItsProjectAndLabel(t *testing.T) {
	c := newClient(t)
	project, label := c.newTag("projects", "p"), c.newTag("labels", "l")
	task := c.create(body{
		"title": "t", "projectId": project.ID, "labelIds": []string{label.ID},
	})
	for _, path := range []string{"/projects/" + project.ID, "/labels/" + label.ID} {
		assert.Equal(t, gone, c.status(http.MethodDelete, path, nil))
	}
	left := c.task(task.ID)
	assert.Empty(t, left.ProjectID)
	assert.Empty(t, left.LabelIDs)
}
