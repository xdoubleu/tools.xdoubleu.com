package mcp_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	todosmcp "tools.xdoubleu.com/apps/todos/api/inbound/mcp"
	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
)

func TestMCPSectionsAndComments(t *testing.T) {
	s := mcpSession(t, []string{"todos"})
	projectID := todostest.NewProject(t, testDB, "Home")

	sectionID := "7f0cc9f8-1c1b-4a3e-bf5f-1c8a0a5b0c12"
	var created todosmcp.CreateSectionResponse
	require.NoError(t, callTool(t, s, "todos_create_section", map[string]any{
		"id": sectionID, "project_id": projectID, "name": " Todo ", "position": 2,
	}, &created))
	assert.Equal(t, sectionID, created.Section.ID)
	assert.Equal(t, projectID, created.Section.ProjectID)
	assert.Equal(t, "Todo", created.Section.Name)
	assert.EqualValues(t, 2, created.Section.Position)

	var listed todosmcp.ListSectionsResponse
	require.NoError(t, callTool(t, s, "todos_list_sections",
		map[string]any{"project_id": projectID}, &listed))
	require.Len(t, listed.Sections, 1)
	assert.Equal(t, created.Section.ID, listed.Sections[0].ID)

	var updated todosmcp.UpdateSectionResponse
	require.NoError(t, callTool(t, s, "todos_update_section", map[string]any{
		"id": created.Section.ID, "name": "Doing",
	}, &updated))
	assert.Equal(t, "Doing", updated.Section.Name)
	assert.EqualValues(t, 2, updated.Section.Position)

	require.NoError(t, callTool(t, s, "todos_update_section", map[string]any{
		"id": created.Section.ID, "position": 0,
	}, &updated))
	assert.Equal(t, "Doing", updated.Section.Name)
	assert.EqualValues(t, 0, updated.Section.Position)

	var added todosmcp.CreateTaskResponse
	require.NoError(t, callTool(t, s, "todos_add_task", map[string]any{
		"title": "Write", "project_id": projectID,
		"section_id": updated.Section.ID,
	}, &added))
	assert.Equal(t, updated.Section.ID, added.Task.SectionID)
	assert.Positive(t, added.Task.Number)

	var changed todosmcp.UpdateTaskResponse
	require.NoError(t, callTool(t, s, "todos_update_task", map[string]any{
		"id": added.Task.ID, "section_id": "",
	}, &changed))
	assert.Empty(t, changed.Task.SectionID)
	assert.Equal(t, projectID, changed.Task.ProjectID)

	require.NoError(t, callTool(t, s, "todos_update_task", map[string]any{
		"id": added.Task.ID, "section_id": updated.Section.ID,
	}, &changed))
	assert.Equal(t, updated.Section.ID, changed.Task.SectionID)

	var comment todosmcp.AddCommentResponse
	require.NoError(t, callTool(t, s, "todos_add_comment", map[string]any{
		"task_id": added.Task.ID, "body": "  hello ",
	}, &comment))
	assert.Equal(t, userID, comment.Comment.Author)
	assert.Equal(t, "hello", comment.Comment.Body)
	assert.NotEmpty(t, comment.Comment.CreatedAt)

	var comments todosmcp.ListCommentsResponse
	require.NoError(t, callTool(t, s, "todos_list_comments", map[string]any{
		"task_id": added.Task.ID,
	}, &comments))
	require.Len(t, comments.Comments, 1)
	assert.Equal(t, comment.Comment.ID, comments.Comments[0].ID)

	var deleted todosmcp.DeleteSectionResponse
	require.NoError(t, callTool(t, s, "todos_delete_section", map[string]any{
		"id": updated.Section.ID,
	}, &deleted))

	var got todosmcp.GetTaskResponse
	require.NoError(t, callTool(t, s, "todos_get_task",
		map[string]any{"id": added.Task.ID}, &got))
	assert.Equal(t, projectID, got.Task.ProjectID)
	assert.Empty(t, got.Task.SectionID)
}

func TestMCPSectionAndCommentErrors(t *testing.T) {
	s := mcpSession(t, []string{"todos"})

	var section todosmcp.CreateSectionResponse
	require.ErrorContains(t, callTool(t, s, "todos_create_section",
		map[string]any{"project_id": "", "name": "x"}, &section),
		"invalid project ID")
	require.ErrorContains(t, callTool(t, s, "todos_create_section",
		map[string]any{"project_id": uuid.NewString(), "name": " "}, &section),
		"name is required")
	require.ErrorContains(t, callTool(t, s, "todos_create_section",
		map[string]any{
			"id": "not-a-uuid", "project_id": uuid.NewString(), "name": "x",
		}, &section), "invalid section ID")

	var updated todosmcp.UpdateSectionResponse
	require.ErrorContains(t, callTool(t, s, "todos_update_section",
		map[string]any{"id": "not-a-uuid"}, &updated), "invalid section ID")
	require.Error(t, callTool(t, s, "todos_delete_section",
		map[string]any{"id": uuid.NewString()}, &todosmcp.DeleteSectionResponse{}))

	var comment todosmcp.AddCommentResponse
	require.ErrorContains(t, callTool(t, s, "todos_add_comment",
		map[string]any{"task_id": "not-a-uuid", "body": "x"}, &comment),
		"invalid task ID")
	require.ErrorContains(t, callTool(t, s, "todos_add_comment",
		map[string]any{"task_id": uuid.NewString(), "body": " "}, &comment),
		"body is required")

	var comments todosmcp.ListCommentsResponse
	require.Error(t, callTool(t, s, "todos_list_comments",
		map[string]any{"task_id": uuid.NewString()}, &comments))

	var task todosmcp.CreateTaskResponse
	require.ErrorContains(t, callTool(t, s, "todos_add_task",
		map[string]any{"title": "x", "section_id": "not-a-uuid"}, &task),
		"invalid section ID")
}
