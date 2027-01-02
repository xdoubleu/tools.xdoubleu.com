//nolint:exhaustruct // sparse tool arguments
package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	todosmcp "tools.xdoubleu.com/apps/todos/api/inbound/mcp"
	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/platform/api/access"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/factoryboard"
	"tools.xdoubleu.com/platform/api/mcptools"
)

// mcpSession serves the app's tools as the test user, holding the todos app.
func mcpSession(t *testing.T, apps []string) *mcp.ClientSession {
	t.Helper()
	return mcpSessionAs(t, apps, nil)
}

// mcpSessionAs serves the app's tools as the test user with extra groups.
func mcpSessionAs(
	t *testing.T, apps, groups []string,
) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	todostest.Clean(t, testDB)
	held := append(append([]string{}, apps...), groups...)

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	testApp.ToolsFor(func(_ context.Context, id string) (string, error) {
		if id != oldUserID {
			return "", errors.New("someone else")
		}
		return userID, nil
	}).RegisterMCPTools(mcptools.NewTools(srv, access.Of("todos")))
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			//nolint:exhaustruct // only the signed-in person and groups matter
			user := shareddomain.User{
				ID: oldUserID, Role: shareddomain.RoleUser, Groups: held,
			}
			return next(context.WithValue(ctx, constants.UserContextKey, user), method, req)
		}
	})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := srv.Connect(ctx, serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = serverSession.Close() })
	c := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil)
	session, err := c.Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func callTool(
	t *testing.T,
	s *mcp.ClientSession,
	name string,
	args map[string]any,
	out any,
) error {
	t.Helper()
	res, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err, name)
	text, ok := res.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	if res.IsError {
		return errors.New(text.Text)
	}
	return json.Unmarshal([]byte(text.Text), out)
}

func TestMCPTasks(t *testing.T) {
	s := mcpSession(t, []string{"todos"})

	projectID := todostest.NewProject(t, testDB, "Home")
	taskID := "6f0cc9f8-1c1b-4a3e-bf5f-1c8a0a5b0c11"
	var added todosmcp.CreateTaskResponse
	require.NoError(t, callTool(t, s, "todos_add_task", map[string]any{
		"id": taskID, "title": "Buy milk", "description": "2 litres", "priority": 2,
		"due_date": todostest.Date(0), "deadline": todostest.Date(1),
		"recur": "every thursday", "project_id": projectID,
	}, &added))
	id := added.Task.ID
	assert.Equal(t, taskID, id)
	assert.Equal(t, "Buy milk", added.Task.Title)
	assert.Equal(t, todostest.Date(1), added.Task.Deadline)
	assert.Equal(t, "every thursday", added.Task.Recur)

	// Only the passed fields change; an empty project_id moves it to the Inbox.
	var updated todosmcp.UpdateTaskResponse
	require.NoError(t, callTool(t, s, "todos_update_task", map[string]any{
		"id": id, "title": "Buy oat milk", "project_id": "", "due_date": todostest.Date(3),
		"deadline": "", "recur": "", "label_ids": []string{},
	}, &updated))
	assert.Equal(t, "Buy oat milk", updated.Task.Title)
	assert.Equal(t, "2 litres", updated.Task.Description)
	assert.EqualValues(t, 2, updated.Task.Priority)
	assert.Empty(t, updated.Task.ProjectID)
	assert.Equal(t, todostest.Date(3), updated.Task.DueDate)
	assert.Empty(t, updated.Task.Deadline)
	assert.Empty(t, updated.Task.Recur)

	// An untouched update keeps everything.
	var same todosmcp.UpdateTaskResponse
	require.NoError(t, callTool(t, s, "todos_update_task",
		map[string]any{"id": id, "priority": 4}, &same))
	assert.Equal(t, "Buy oat milk", same.Task.Title)
	assert.Equal(t, todostest.Date(3), same.Task.DueDate)
	assert.EqualValues(t, 4, same.Task.Priority)

	var inbox todosmcp.ListTasksResponse
	require.NoError(t, callTool(t, s, "todos_list_tasks",
		map[string]any{"view": "inbox"}, &inbox))
	require.Len(t, inbox.Tasks, 1)

	var open todosmcp.ListTasksResponse
	require.NoError(t, callTool(t, s, "todos_list_tasks",
		map[string]any{"view": "open"}, &open))
	require.Len(t, open.Tasks, 1)

	var got todosmcp.GetTaskResponse
	require.NoError(t, callTool(t, s, "todos_get_task", map[string]any{"id": id}, &got))
	assert.False(t, got.Task.Done)

	var done todosmcp.SetTaskDoneResponse
	require.NoError(t, callTool(t, s, "todos_complete_task",
		map[string]any{"id": id}, &done))
	assert.True(t, done.Task.Done)

	var finished todosmcp.ListTasksResponse
	require.NoError(t, callTool(t, s, "todos_list_tasks",
		map[string]any{"view": "done"}, &finished))
	assert.Len(t, finished.Tasks, 1)

	require.NoError(t, callTool(t, s, "todos_complete_task",
		map[string]any{"id": id, "reopen": true}, &done))
	assert.False(t, done.Task.Done)

	var projects todosmcp.ListProjectsResponse
	require.NoError(t, callTool(t, s, "todos_list_projects", map[string]any{}, &projects))
	assert.Len(t, projects.Projects, 1)
	var labels todosmcp.ListLabelsResponse
	require.NoError(t, callTool(t, s, "todos_list_labels", map[string]any{}, &labels))
	assert.Empty(t, labels.Labels)
}

func TestMCPFactoryBoardForAdmins(t *testing.T) {
	s := mcpSessionAs(t, []string{"todos"}, []string{"factory_admin"})

	var projects todosmcp.ListProjectsResponse
	require.NoError(t, callTool(t, s, "todos_list_projects",
		map[string]any{}, &projects))
	var factory *todosmcp.Project
	for i := range projects.Projects {
		if projects.Projects[i].ID == factoryboard.ProjectID {
			factory = &projects.Projects[i]
		}
	}
	require.NotNil(t, factory)
	assert.Equal(t, "Factory", factory.Name)
	assert.True(t, factory.Locked)

	var sections todosmcp.ListSectionsResponse
	require.NoError(t, callTool(t, s, "todos_list_sections",
		map[string]any{"project_id": factoryboard.ProjectID}, &sections))
	require.Len(t, sections.Sections, 7)
	ready := sections.Sections[1]
	assert.Equal(t, "Ready", ready.Name)

	var added todosmcp.CreateTaskResponse
	require.NoError(t, callTool(t, s, "todos_add_task", map[string]any{
		"title": "Ship the board", "project_id": factoryboard.ProjectID,
		"section_id": ready.ID, "priority": 2,
	}, &added))
	assert.Equal(t, factoryboard.ProjectID, added.Task.ProjectID)
	assert.Equal(t, ready.ID, added.Task.SectionID)
	var owner string
	require.NoError(t, testDB.QueryRow(t.Context(),
		"SELECT owner_user_id FROM todos.tasks WHERE id = $1", added.Task.ID,
	).Scan(&owner))
	assert.Equal(t, userID, owner)

	// Shared board tasks stay out of the admin's personal list.
	var personal todosmcp.ListTasksResponse
	require.NoError(t, callTool(t, s, "todos_list_tasks",
		map[string]any{}, &personal))
	assert.Empty(t, personal.Tasks)
	var board todosmcp.ListTasksResponse
	require.NoError(t, callTool(t, s, "todos_list_tasks", map[string]any{
		"project_id": factoryboard.ProjectID,
	}, &board))
	require.Len(t, board.Tasks, 1)
	assert.Equal(t, added.Task.ID, board.Tasks[0].ID)

	var comment todosmcp.AddCommentResponse
	require.NoError(t, callTool(t, s, "todos_add_comment",
		map[string]any{"task_id": added.Task.ID, "body": "hello"}, &comment))
	assert.Equal(t, userID, comment.Comment.Author)

	var done todosmcp.SetTaskDoneResponse
	require.NoError(t, callTool(t, s, "todos_complete_task",
		map[string]any{"id": added.Task.ID}, &done))
	assert.True(t, done.Task.Done)

	var section todosmcp.CreateSectionResponse
	require.NoError(t, callTool(t, s, "todos_create_section", map[string]any{
		"project_id": factoryboard.ProjectID, "name": "Triage", "position": 7,
	}, &section))
	require.NoError(t, callTool(t, s, "todos_delete_section",
		map[string]any{"id": section.Section.ID}, &todosmcp.DeleteSectionResponse{}))
}

func TestMCPFactoryBoardIsOnlyForAdmins(t *testing.T) {
	s := mcpSession(t, []string{"todos"})

	var projects todosmcp.ListProjectsResponse
	require.NoError(t, callTool(t, s, "todos_list_projects",
		map[string]any{}, &projects))
	for _, project := range projects.Projects {
		assert.NotEqual(t, factoryboard.ProjectID, project.ID)
	}

	var sections todosmcp.ListSectionsResponse
	require.NoError(t, callTool(t, s, "todos_list_sections",
		map[string]any{"project_id": factoryboard.ProjectID}, &sections))
	assert.Empty(t, sections.Sections)

	var tasks todosmcp.ListTasksResponse
	require.NoError(t, callTool(t, s, "todos_list_tasks", map[string]any{
		"project_id": factoryboard.ProjectID,
	}, &tasks))
	assert.Empty(t, tasks.Tasks)

	var added todosmcp.CreateTaskResponse
	require.Error(t, callTool(t, s, "todos_add_task", map[string]any{
		"title": "sneaky", "project_id": factoryboard.ProjectID,
	}, &added))
	assert.Empty(t, added.Task)

	var section todosmcp.CreateSectionResponse
	require.Error(t, callTool(t, s, "todos_create_section", map[string]any{
		"project_id": factoryboard.ProjectID, "name": "Triage",
	}, &section))
	assert.Empty(t, section.Section)
}

func TestMCPTaskErrors(t *testing.T) {
	s := mcpSession(t, []string{"todos"})

	var out todosmcp.ListTasksResponse
	require.ErrorContains(t, callTool(t, s, "todos_list_tasks",
		map[string]any{"view": "someday"}, &out), "view must be")

	var add todosmcp.CreateTaskResponse
	require.ErrorContains(t, callTool(t, s, "todos_add_task",
		map[string]any{"title": " "}, &add), "title is required")

	var upd todosmcp.UpdateTaskResponse
	require.ErrorContains(t, callTool(t, s, "todos_update_task",
		map[string]any{"id": "not-a-uuid"}, &upd), "invalid task ID")
}

func TestMCPWriteNeedsAppAccess(t *testing.T) {
	s := mcpSession(t, nil)
	var out todosmcp.CreateTaskResponse
	require.Error(t, callTool(t, s, "todos_add_task",
		map[string]any{"title": "x"}, &out))
}
