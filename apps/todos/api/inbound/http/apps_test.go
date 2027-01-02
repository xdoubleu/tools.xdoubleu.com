package http_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
	"tools.xdoubleu.com/common/api/access"
	todoclient "tools.xdoubleu.com/common/api/clients/todos"
	"tools.xdoubleu.com/common/api/gate"
	"tools.xdoubleu.com/common/api/kit/logging"
)

func appRoutes() http.Handler {
	mux := http.NewServeMux()
	testApp.RoutesForApps(gate.New(
		mux, logging.NewNopLogger(), testApp.SignIn(), access.Of("todos"),
	))
	return mux
}

func TestAppsCanManageTasksForSomeone(t *testing.T) {
	todostest.Clean(t, testDB)
	server := httptest.NewServer(appRoutes())
	defer server.Close()
	client := todoclient.NewClient(server.URL, "the key")

	project, err := client.CreateProject(t.Context(), todostest.UserID, "Learning paths")
	require.NoError(t, err)
	assert.True(t, project.Locked)
	projects, err := client.ListProjects(t.Context(), todostest.UserID)
	require.NoError(t, err)
	require.Len(t, projects, 1)
	assert.Equal(t, project.ID, projects[0].ID)
	assert.True(t, projects[0].Locked)

	taskID := uuid.NewString()
	task, err := client.CreateTask(t.Context(), todostest.UserID, todoclient.NewTask{
		ID: taskID, Title: "Read a chapter", Description: "Go path",
		ProjectID: project.ID, DueDate: "", Recur: "",
	})
	require.NoError(t, err)
	assert.Equal(t, taskID, task.ID)

	tasks, err := client.ListTasks(t.Context(), todostest.UserID, project.ID, "open")
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	assert.Equal(t, "Read a chapter", tasks[0].Title)

	require.NoError(t, client.DeleteTask(t.Context(), todostest.UserID, taskID))
	tasks, err = client.ListTasks(t.Context(), todostest.UserID, project.ID, "open")
	require.NoError(t, err)
	assert.Empty(t, tasks)
}
