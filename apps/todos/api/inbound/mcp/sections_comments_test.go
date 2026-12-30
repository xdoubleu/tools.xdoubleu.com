package mcp_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
	todosv1 "tools.xdoubleu.com/gen/todos/v1"
)

func TestMCPSectionsAndComments(t *testing.T) {
	s := mcpSession(t, []string{"todos"})
	c := todostest.NewClient(t, testApp, testDB)

	project, err := c.CreateProject(t.Context(), &todosv1.CreateProjectRequest{
		Name: "Home",
	})
	require.NoError(t, err)
	projectID := project.Project.Id

	var created todosv1.CreateSectionResponse
	require.NoError(t, callTool(t, s, "todos_create_section", map[string]any{
		"project_id": projectID, "name": " Todo ", "position": 2,
	}, &created))
	assert.Equal(t, projectID, created.Section.ProjectId)
	assert.Equal(t, "Todo", created.Section.Name)
	assert.EqualValues(t, 2, created.Section.Position)

	var listed todosv1.ListSectionsResponse
	require.NoError(t, callTool(t, s, "todos_list_sections",
		map[string]any{"project_id": projectID}, &listed))
	require.Len(t, listed.Sections, 1)
	assert.Equal(t, created.Section.Id, listed.Sections[0].Id)

	var updated todosv1.UpdateSectionResponse
	require.NoError(t, callTool(t, s, "todos_update_section", map[string]any{
		"id": created.Section.Id, "name": "Doing",
	}, &updated))
	assert.Equal(t, "Doing", updated.Section.Name)
	assert.EqualValues(t, 2, updated.Section.Position)

	require.NoError(t, callTool(t, s, "todos_update_section", map[string]any{
		"id": created.Section.Id, "position": 0,
	}, &updated))
	assert.Equal(t, "Doing", updated.Section.Name)
	assert.EqualValues(t, 0, updated.Section.Position)

	var added todosv1.CreateTaskResponse
	require.NoError(t, callTool(t, s, "todos_add_task", map[string]any{
		"title": "Write", "project_id": projectID,
		"section_id": updated.Section.Id,
	}, &added))
	assert.Equal(t, updated.Section.Id, added.Task.SectionId)
	assert.Positive(t, added.Task.Number)

	var changed todosv1.UpdateTaskResponse
	require.NoError(t, callTool(t, s, "todos_update_task", map[string]any{
		"id": added.Task.Id, "section_id": "",
	}, &changed))
	assert.Empty(t, changed.Task.SectionId)
	assert.Equal(t, projectID, changed.Task.ProjectId)

	require.NoError(t, callTool(t, s, "todos_update_task", map[string]any{
		"id": added.Task.Id, "section_id": updated.Section.Id,
	}, &changed))
	assert.Equal(t, updated.Section.Id, changed.Task.SectionId)

	var comment todosv1.AddCommentResponse
	require.NoError(t, callTool(t, s, "todos_add_comment", map[string]any{
		"task_id": added.Task.Id, "body": "  hello ",
	}, &comment))
	assert.Equal(t, "agent", comment.Comment.Author)
	assert.Equal(t, "hello", comment.Comment.Body)
	assert.NotEmpty(t, comment.Comment.CreatedAt)

	var comments todosv1.ListCommentsResponse
	require.NoError(t, callTool(t, s, "todos_list_comments", map[string]any{
		"task_id": added.Task.Id,
	}, &comments))
	require.Len(t, comments.Comments, 1)
	assert.Equal(t, comment.Comment.Id, comments.Comments[0].Id)

	var deleted todosv1.DeleteSectionResponse
	require.NoError(t, callTool(t, s, "todos_delete_section", map[string]any{
		"id": updated.Section.Id,
	}, &deleted))

	var got todosv1.GetTaskResponse
	require.NoError(t, callTool(t, s, "todos_get_task",
		map[string]any{"id": added.Task.Id}, &got))
	assert.Equal(t, projectID, got.Task.ProjectId)
	assert.Empty(t, got.Task.SectionId)
}

func TestMCPSectionAndCommentErrors(t *testing.T) {
	s := mcpSession(t, []string{"todos"})

	var section todosv1.CreateSectionResponse
	require.ErrorContains(t, callTool(t, s, "todos_create_section",
		map[string]any{"project_id": "", "name": "x"}, &section),
		"invalid project ID")
	require.ErrorContains(t, callTool(t, s, "todos_create_section",
		map[string]any{"project_id": uuid.NewString(), "name": " "}, &section),
		"name is required")

	var updated todosv1.UpdateSectionResponse
	require.ErrorContains(t, callTool(t, s, "todos_update_section",
		map[string]any{"id": "not-a-uuid"}, &updated), "invalid section ID")
	require.Error(t, callTool(t, s, "todos_delete_section",
		map[string]any{"id": uuid.NewString()}, &todosv1.DeleteSectionResponse{}))

	var comment todosv1.AddCommentResponse
	require.ErrorContains(t, callTool(t, s, "todos_add_comment",
		map[string]any{"task_id": "not-a-uuid", "body": "x"}, &comment),
		"invalid task ID")
	require.ErrorContains(t, callTool(t, s, "todos_add_comment",
		map[string]any{"task_id": uuid.NewString(), "body": " "}, &comment),
		"body is required")

	var comments todosv1.ListCommentsResponse
	require.Error(t, callTool(t, s, "todos_list_comments",
		map[string]any{"task_id": uuid.NewString()}, &comments))

	var task todosv1.CreateTaskResponse
	require.ErrorContains(t, callTool(t, s, "todos_add_task",
		map[string]any{"title": "x", "section_id": "not-a-uuid"}, &task),
		"invalid section ID")
}
