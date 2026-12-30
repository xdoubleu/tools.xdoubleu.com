//nolint:exhaustruct // sparse tool arguments
package mcp_test

import (
	"context"
	"errors"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
	todosv1 "tools.xdoubleu.com/gen/todos/v1"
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
			user := shareddomain.User{ID: oldUserID, AppAccess: held}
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
	out proto.Message,
) error {
	t.Helper()
	res, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err, name)
	text, ok := res.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	if res.IsError {
		return errors.New(text.Text)
	}
	return protojson.Unmarshal([]byte(text.Text), out)
}

func TestMCPTasks(t *testing.T) {
	s := mcpSession(t, []string{"todos"})

	var project todosv1.CreateProjectResponse
	{
		c := todostest.NewClient(t, testApp, testDB)
		p, err := c.CreateProject(t.Context(), &todosv1.CreateProjectRequest{Name: "Home"})
		require.NoError(t, err)
		project.Project = p.Project
	}

	var added todosv1.CreateTaskResponse
	require.NoError(t, callTool(t, s, "todos_add_task", map[string]any{
		"title": "Buy milk", "description": "2 litres", "priority": 2,
		"due_date": todostest.Date(0), "project_id": project.Project.Id,
	}, &added))
	id := added.Task.Id
	assert.Equal(t, "Buy milk", added.Task.Title)

	// Only the passed fields change; an empty project_id moves it to the Inbox.
	var updated todosv1.UpdateTaskResponse
	require.NoError(t, callTool(t, s, "todos_update_task", map[string]any{
		"id": id, "title": "Buy oat milk", "project_id": "", "due_date": todostest.Date(3),
		"label_ids": []string{},
	}, &updated))
	assert.Equal(t, "Buy oat milk", updated.Task.Title)
	assert.Equal(t, "2 litres", updated.Task.Description)
	assert.EqualValues(t, 2, updated.Task.Priority)
	assert.Empty(t, updated.Task.ProjectId)
	assert.Equal(t, todostest.Date(3), updated.Task.DueDate)

	// An untouched update keeps everything.
	var same todosv1.UpdateTaskResponse
	require.NoError(t, callTool(t, s, "todos_update_task",
		map[string]any{"id": id, "priority": 4}, &same))
	assert.Equal(t, "Buy oat milk", same.Task.Title)
	assert.Equal(t, todostest.Date(3), same.Task.DueDate)
	assert.EqualValues(t, 4, same.Task.Priority)

	var inbox todosv1.ListTasksResponse
	require.NoError(t, callTool(t, s, "todos_list_tasks",
		map[string]any{"view": "inbox"}, &inbox))
	require.Len(t, inbox.Tasks, 1)

	var got todosv1.GetTaskResponse
	require.NoError(t, callTool(t, s, "todos_get_task", map[string]any{"id": id}, &got))
	assert.False(t, got.Task.Done)

	var done todosv1.SetTaskDoneResponse
	require.NoError(t, callTool(t, s, "todos_complete_task",
		map[string]any{"id": id}, &done))
	assert.True(t, done.Task.Done)

	var finished todosv1.ListTasksResponse
	require.NoError(t, callTool(t, s, "todos_list_tasks",
		map[string]any{"view": "done"}, &finished))
	assert.Len(t, finished.Tasks, 1)

	require.NoError(t, callTool(t, s, "todos_complete_task",
		map[string]any{"id": id, "reopen": true}, &done))
	assert.False(t, done.Task.Done)

	var projects todosv1.ListProjectsResponse
	require.NoError(t, callTool(t, s, "todos_list_projects", map[string]any{}, &projects))
	assert.Len(t, projects.Projects, 1)
	var labels todosv1.ListLabelsResponse
	require.NoError(t, callTool(t, s, "todos_list_labels", map[string]any{}, &labels))
	assert.Empty(t, labels.Labels)
}

func TestMCPFactoryBoardForAdmins(t *testing.T) {
	s := mcpSessionAs(t, []string{"todos"}, []string{factoryboard.AdminGroup})

	var projects todosv1.ListProjectsResponse
	require.NoError(t, callTool(t, s, "todos_list_projects",
		map[string]any{}, &projects))
	var factory *todosv1.Project
	for _, project := range projects.Projects {
		if project.Id == factoryboard.ProjectID {
			factory = project
		}
	}
	require.NotNil(t, factory)
	assert.Equal(t, "Factory", factory.Name)

	var sections todosv1.ListSectionsResponse
	require.NoError(t, callTool(t, s, "todos_list_sections",
		map[string]any{"project_id": factoryboard.ProjectID}, &sections))
	require.Len(t, sections.Sections, 7)
	ready := sections.Sections[1]
	assert.Equal(t, "Ready", ready.Name)

	var added todosv1.CreateTaskResponse
	require.NoError(t, callTool(t, s, "todos_add_task", map[string]any{
		"title": "Ship the board", "project_id": factoryboard.ProjectID,
		"section_id": ready.Id, "priority": 2,
	}, &added))
	assert.Equal(t, factoryboard.ProjectID, added.Task.ProjectId)
	assert.Equal(t, ready.Id, added.Task.SectionId)
	var owner string
	require.NoError(t, testDB.QueryRow(t.Context(),
		"SELECT owner_user_id FROM todos.tasks WHERE id = $1", added.Task.Id,
	).Scan(&owner))
	assert.Equal(t, userID, owner)

	// Shared board tasks stay out of the admin's personal list.
	var personal todosv1.ListTasksResponse
	require.NoError(t, callTool(t, s, "todos_list_tasks",
		map[string]any{}, &personal))
	assert.Empty(t, personal.Tasks)
	var board todosv1.ListTasksResponse
	require.NoError(t, callTool(t, s, "todos_list_tasks", map[string]any{
		"project_id": factoryboard.ProjectID,
	}, &board))
	require.Len(t, board.Tasks, 1)
	assert.Equal(t, added.Task.Id, board.Tasks[0].Id)

	var comment todosv1.AddCommentResponse
	require.NoError(t, callTool(t, s, "todos_add_comment",
		map[string]any{"task_id": added.Task.Id, "body": "hello"}, &comment))
	assert.Equal(t, userID, comment.Comment.Author)

	var done todosv1.SetTaskDoneResponse
	require.NoError(t, callTool(t, s, "todos_complete_task",
		map[string]any{"id": added.Task.Id}, &done))
	assert.True(t, done.Task.Done)

	var section todosv1.CreateSectionResponse
	require.NoError(t, callTool(t, s, "todos_create_section", map[string]any{
		"project_id": factoryboard.ProjectID, "name": "Triage", "position": 7,
	}, &section))
	require.NoError(t, callTool(t, s, "todos_delete_section",
		map[string]any{"id": section.Section.Id}, &todosv1.DeleteSectionResponse{}))
}

func TestMCPFactoryBoardIsOnlyForAdmins(t *testing.T) {
	s := mcpSession(t, []string{"todos"})

	var projects todosv1.ListProjectsResponse
	require.NoError(t, callTool(t, s, "todos_list_projects",
		map[string]any{}, &projects))
	for _, project := range projects.Projects {
		assert.NotEqual(t, factoryboard.ProjectID, project.Id)
	}

	var sections todosv1.ListSectionsResponse
	require.NoError(t, callTool(t, s, "todos_list_sections",
		map[string]any{"project_id": factoryboard.ProjectID}, &sections))
	assert.Empty(t, sections.Sections)

	var tasks todosv1.ListTasksResponse
	require.NoError(t, callTool(t, s, "todos_list_tasks", map[string]any{
		"project_id": factoryboard.ProjectID,
	}, &tasks))
	assert.Empty(t, tasks.Tasks)

	var added todosv1.CreateTaskResponse
	require.Error(t, callTool(t, s, "todos_add_task", map[string]any{
		"title": "sneaky", "project_id": factoryboard.ProjectID,
	}, &added))
	assert.Empty(t, added.Task)

	var section todosv1.CreateSectionResponse
	require.Error(t, callTool(t, s, "todos_create_section", map[string]any{
		"project_id": factoryboard.ProjectID, "name": "Triage",
	}, &section))
	assert.Empty(t, section.Section)
}

func TestMCPTaskErrors(t *testing.T) {
	s := mcpSession(t, []string{"todos"})

	var out todosv1.ListTasksResponse
	require.ErrorContains(t, callTool(t, s, "todos_list_tasks",
		map[string]any{"view": "someday"}, &out), "view must be")

	var add todosv1.CreateTaskResponse
	require.ErrorContains(t, callTool(t, s, "todos_add_task",
		map[string]any{"title": " "}, &add), "title is required")

	var upd todosv1.UpdateTaskResponse
	require.ErrorContains(t, callTool(t, s, "todos_update_task",
		map[string]any{"id": "not-a-uuid"}, &upd), "invalid task ID")
}

func TestMCPWriteNeedsAppAccess(t *testing.T) {
	s := mcpSession(t, nil)
	var out todosv1.CreateTaskResponse
	require.Error(t, callTool(t, s, "todos_add_task",
		map[string]any{"title": "x"}, &out))
}
