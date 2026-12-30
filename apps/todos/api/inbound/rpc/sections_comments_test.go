package rpc_test

import (
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
	todosv1 "tools.xdoubleu.com/gen/todos/v1"
)

//nolint:funlen // one flow covers the section CRUD and task rules
func TestSections(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()
	proj, err := c.CreateProject(ctx, &todosv1.CreateProjectRequest{Name: "Home"})
	require.NoError(t, err)
	other, err := c.CreateProject(ctx, &todosv1.CreateProjectRequest{Name: "Work"})
	require.NoError(t, err)

	id := uuid.NewString()
	created, err := c.CreateSection(ctx, &todosv1.CreateSectionRequest{
		Id: id, ProjectId: proj.Project.Id, Name: " Todo ", Position: 2,
	})
	require.NoError(t, err)
	assert.Equal(t, id, created.Section.Id)
	assert.Equal(t, proj.Project.Id, created.Section.ProjectId)
	assert.Equal(t, "Todo", created.Section.Name)
	assert.Equal(t, int32(2), created.Section.Position)

	again, err := c.CreateSection(ctx, &todosv1.CreateSectionRequest{
		Id: id, ProjectId: proj.Project.Id, Name: "Todo", Position: 2,
	})
	require.NoError(t, err)
	assert.Equal(t, id, again.Section.Id)

	second, err := c.CreateSection(ctx, &todosv1.CreateSectionRequest{
		ProjectId: proj.Project.Id, Name: "Doing", Position: 1,
	})
	require.NoError(t, err)
	otherSection, err := c.CreateSection(ctx, &todosv1.CreateSectionRequest{
		ProjectId: other.Project.Id, Name: "Later",
	})
	require.NoError(t, err)

	list, err := c.ListSections(ctx, &todosv1.ListSectionsRequest{})
	require.NoError(t, err)
	require.Len(t, list.Sections, 3)
	assert.Equal(t, otherSection.Section.Id, list.Sections[0].Id)
	assert.Equal(t, second.Section.Id, list.Sections[1].Id)
	assert.Equal(t, created.Section.Id, list.Sections[2].Id)

	filtered, err := c.ListSections(ctx, &todosv1.ListSectionsRequest{
		ProjectId: other.Project.Id,
	})
	require.NoError(t, err)
	require.Len(t, filtered.Sections, 1)
	assert.Equal(t, otherSection.Section.Id, filtered.Sections[0].Id)

	updated, err := c.UpdateSection(ctx, &todosv1.UpdateSectionRequest{
		Id: id, Name: "Done", Position: 4,
	})
	require.NoError(t, err)
	assert.Equal(t, "Done", updated.Section.Name)
	assert.Equal(t, int32(4), updated.Section.Position)

	_, err = c.CreateSection(ctx, &todosv1.CreateSectionRequest{
		ProjectId: proj.Project.Id, Name: " ",
	})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.CreateSection(ctx, &todosv1.CreateSectionRequest{
		ProjectId: "nope", Name: "x",
	})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.UpdateSection(ctx, &todosv1.UpdateSectionRequest{
		Id: id, Name: strings.Repeat("x", 101),
	})
	requireCode(t, err, connect.CodeInvalidArgument)

	task, err := c.CreateTask(ctx, &todosv1.CreateTaskRequest{
		Title: "x", ProjectId: proj.Project.Id, SectionId: id,
	})
	require.NoError(t, err)
	assert.Equal(t, id, task.Task.SectionId)
	assert.Positive(t, task.Task.Number)

	_, err = c.CreateTask(ctx, &todosv1.CreateTaskRequest{
		Title: "x", ProjectId: other.Project.Id, SectionId: id,
	})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.CreateTask(ctx, &todosv1.CreateTaskRequest{
		Title: "x", SectionId: id,
	})
	requireCode(t, err, connect.CodeInvalidArgument)

	moved, err := c.UpdateTask(ctx, &todosv1.UpdateTaskRequest{
		Id: task.Task.Id, Title: "x", ProjectId: other.Project.Id,
	})
	require.NoError(t, err)
	assert.Equal(t, other.Project.Id, moved.Task.ProjectId)
	assert.Empty(t, moved.Task.SectionId)

	_, err = c.DeleteSection(ctx, &todosv1.DeleteSectionRequest{Id: id})
	require.NoError(t, err)
	_, err = c.DeleteSection(ctx, &todosv1.DeleteSectionRequest{Id: id})
	requireCode(t, err, connect.CodeNotFound)
}

func TestComments(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()
	task, err := c.CreateTask(ctx, &todosv1.CreateTaskRequest{Title: "Talk"})
	require.NoError(t, err)

	list, err := c.ListComments(ctx, &todosv1.ListCommentsRequest{
		TaskId: task.Task.Id,
	})
	require.NoError(t, err)
	assert.Empty(t, list.Comments)

	first, err := c.AddComment(ctx, &todosv1.AddCommentRequest{
		TaskId: task.Task.Id, Body: "  hello ",
	})
	require.NoError(t, err)
	assert.NotEmpty(t, first.Comment.Id)
	assert.Equal(t, task.Task.Id, first.Comment.TaskId)
	assert.Equal(t, todostest.UserID, first.Comment.Author)
	assert.Equal(t, "hello", first.Comment.Body)
	assert.NotEmpty(t, first.Comment.CreatedAt)

	second, err := c.AddComment(ctx, &todosv1.AddCommentRequest{
		TaskId: task.Task.Id, Body: "again",
	})
	require.NoError(t, err)
	list, err = c.ListComments(ctx, &todosv1.ListCommentsRequest{
		TaskId: task.Task.Id,
	})
	require.NoError(t, err)
	require.Len(t, list.Comments, 2)
	assert.Equal(t, first.Comment.Id, list.Comments[0].Id)
	assert.Equal(t, second.Comment.Id, list.Comments[1].Id)

	for _, body := range []string{" ", "", strings.Repeat("x", 10001)} {
		_, err = c.AddComment(ctx, &todosv1.AddCommentRequest{
			TaskId: task.Task.Id, Body: body,
		})
		requireCode(t, err, connect.CodeInvalidArgument)
	}
	_, err = c.AddComment(ctx, &todosv1.AddCommentRequest{
		TaskId: "nope", Body: "x",
	})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.ListComments(ctx, &todosv1.ListCommentsRequest{TaskId: "nope"})
	requireCode(t, err, connect.CodeInvalidArgument)
}

func TestSectionsAndComments_OtherUsersRowsAreInvisible(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()
	rows := otherUsersRows(t)
	proj, err := c.CreateProject(ctx, &todosv1.CreateProjectRequest{Name: "Mine"})
	require.NoError(t, err)

	_, err = c.ListSections(ctx, &todosv1.ListSectionsRequest{
		ProjectId: rows.project,
	})
	require.NoError(t, err)
	_, err = c.CreateSection(ctx, &todosv1.CreateSectionRequest{
		ProjectId: rows.project, Name: "x",
	})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.UpdateSection(ctx, &todosv1.UpdateSectionRequest{
		Id: rows.section, Name: "x",
	})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.DeleteSection(ctx, &todosv1.DeleteSectionRequest{
		Id: rows.section,
	})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.CreateTask(ctx, &todosv1.CreateTaskRequest{
		Title: "x", ProjectId: proj.Project.Id, SectionId: rows.section,
	})
	requireCode(t, err, connect.CodeNotFound)

	_, err = c.ListComments(ctx, &todosv1.ListCommentsRequest{TaskId: rows.task})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.AddComment(ctx, &todosv1.AddCommentRequest{
		TaskId: rows.task, Body: "x",
	})
	requireCode(t, err, connect.CodeNotFound)

	sections, err := c.ListSections(ctx, &todosv1.ListSectionsRequest{})
	require.NoError(t, err)
	assert.Empty(t, sections.Sections)
}
