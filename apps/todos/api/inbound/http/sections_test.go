package http_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	todoshttp "tools.xdoubleu.com/apps/todos/api/inbound/http"
)

func (c client) newSection(projectID, name string, position int) todoshttp.Section {
	c.t.Helper()
	return want[todoshttp.Section](
		c, created, http.MethodPost, "/sections",
		body{"projectId": projectID, "name": name, "position": position},
	)
}

func (c client) sections(query string) []todoshttp.Section {
	c.t.Helper()
	return want[[]todoshttp.Section](
		c, ok, http.MethodGet, "/sections"+query, nil,
	)
}

func TestSections(t *testing.T) {
	c := newClient(t)
	project := c.newTag("projects", "Home")
	other := c.newTag("projects", "Work")

	id := uuid.NewString()
	second := want[todoshttp.Section](
		c, created, http.MethodPost, "/sections",
		body{"projectId": project.ID, "name": " b ", "position": 2, "id": id},
	)
	assert.Equal(t, todoshttp.Section{
		ID: id, ProjectID: project.ID, Name: "b", Position: 2,
	}, second)

	// The same id adds a section once.
	again := want[todoshttp.Section](
		c, created, http.MethodPost, "/sections",
		body{"projectId": project.ID, "name": "b", "position": 2, "id": id},
	)
	assert.Equal(t, second, again)

	first := c.newSection(project.ID, "a", 1)
	otherSection := c.newSection(other.ID, "c", 0)
	assert.Equal(t, []todoshttp.Section{otherSection, first, second}, c.sections(""))
	assert.Equal(t, []todoshttp.Section{first, second},
		c.sections("?projectId="+project.ID))
	assert.Equal(t, []todoshttp.Section{otherSection},
		c.sections("?projectId="+other.ID))

	path := "/sections/" + id
	renamed := want[todoshttp.Section](c, ok, http.MethodPut, path, body{
		"name": "doing",
	})
	assert.Equal(t, todoshttp.Section{
		ID: id, ProjectID: project.ID, Name: "doing", Position: 2,
	}, renamed)
	moved := want[todoshttp.Section](c, ok, http.MethodPut, path, body{
		"name": "doing", "position": 0,
	})
	assert.Equal(t, 0, moved.Position)

	for _, in := range []body{
		{"name": " ", "projectId": project.ID},
		{"name": strings.Repeat("x", 101), "projectId": project.ID},
		{"name": "x", "projectId": "nope"},
		{"name": "x"},
	} {
		assert.Equal(t, refused, c.status(http.MethodPost, "/sections", in))
	}
	assert.Equal(t, unknown, c.status(http.MethodPost, "/sections",
		body{"name": "x", "projectId": uuid.NewString()}))
	assert.Equal(t, refused, c.status(http.MethodPut, path, body{"name": ""}))
	assert.Equal(t, refused, c.status(http.MethodPut, path,
		body{"name": strings.Repeat("x", 101)}))
	assert.Equal(t, refused, c.status(http.MethodGet, "/sections?projectId=x", nil))

	assert.Equal(t, gone, c.status(http.MethodDelete, path, nil))
	assert.Equal(t, unknown, c.status(http.MethodDelete, path, nil))
	assert.Equal(t, []todoshttp.Section{otherSection, first}, c.sections(""))
}

func TestSectionOwnershipAndTaskRules(t *testing.T) {
	c := newClient(t)
	project := c.newTag("projects", "Home")
	other := c.newTag("projects", "Work")
	section := c.newSection(project.ID, "Todo", 0)
	otherSection := c.newSection(other.ID, "Doing", 0)

	theirProject := foreign(t, "projects", "name")
	var theirSection string
	require.NoError(t, testDB.QueryRow(context.Background(), `
		INSERT INTO todos.sections (owner_user_id, project_id, name)
		VALUES ($1, $2, 'x') RETURNING id::text`,
		otherUserID, theirProject).Scan(&theirSection))
	t.Cleanup(func() {
		_, err := testDB.Exec(context.Background(),
			"DELETE FROM todos.sections WHERE owner_user_id = $1", otherUserID)
		require.NoError(t, err)
	})

	for _, id := range []string{theirSection, uuid.NewString(), "x"} {
		path := "/sections/" + id
		assert.Equal(t, unknown,
			c.status(http.MethodPut, path, body{"name": "x"}))
		assert.Equal(t, unknown, c.status(http.MethodDelete, path, nil))
	}
	assert.Equal(t, unknown, c.status(http.MethodPost, "/sections",
		body{"name": "x", "projectId": theirProject}))

	task := c.create(body{
		"title": "in section", "projectId": project.ID, "sectionId": section.ID,
	})
	assert.Equal(t, section.ID, task.SectionID)

	// Section without project, mismatched project or foreign section is refused.
	for name, in := range map[string]body{
		"no project": {"title": "x", "sectionId": section.ID},
		"mismatch":   {"title": "x", "projectId": other.ID, "sectionId": section.ID},
		"bad id":     {"title": "x", "projectId": project.ID, "sectionId": "nope"},
	} {
		status, raw := c.send(http.MethodPost, "/tasks", in)
		assert.Equal(t, refused, status, "%s: %s", name, raw)
	}
	assert.Equal(t, unknown, c.status(http.MethodPost, "/tasks", body{
		"title": "x", "projectId": project.ID, "sectionId": theirSection,
	}))

	// Moving to another project clears the section unless a new one is given.
	moved := want[todoshttp.Task](c, ok, http.MethodPut, "/tasks/"+task.ID,
		body{"title": "moved", "projectId": other.ID})
	assert.Empty(t, moved.SectionID)
	assert.Equal(t, other.ID, moved.ProjectID)
	moved = want[todoshttp.Task](c, ok, http.MethodPut, "/tasks/"+task.ID,
		body{"title": "moved", "projectId": other.ID, "sectionId": otherSection.ID})
	assert.Equal(t, otherSection.ID, moved.SectionID)

	// Deleting a section leaves the task in its project.
	assert.Equal(t, gone,
		c.status(http.MethodDelete, "/sections/"+otherSection.ID, nil))
	left := c.task(task.ID)
	assert.Equal(t, other.ID, left.ProjectID)
	assert.Empty(t, left.SectionID)

	// Deleting a project removes its sections.
	assert.Equal(t, gone,
		c.status(http.MethodDelete, "/projects/"+project.ID, nil))
	assert.Empty(t, c.sections("?projectId="+project.ID))
}

func TestRepeatingTaskCopiesSection(t *testing.T) {
	c := newClient(t)
	project := c.newTag("projects", "Home")
	section := c.newSection(project.ID, "Todo", 0)
	task := c.create(body{
		"title": "Bins", "projectId": project.ID, "sectionId": section.ID,
		"recur": "every 7 days",
	})
	c.setDone(task.ID, true)
	open := c.list("")
	require.Len(t, open, 1)
	next := c.task(open[0])
	assert.Equal(t, section.ID, next.SectionID)
	assert.NotEqual(t, task.Number, next.Number)
}
