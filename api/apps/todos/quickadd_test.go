package todos_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	todosv1 "tools.xdoubleu.com/gen/todos/v1"
)

func TestQuickAdd_CreatesProjectLabelsAndFields(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()

	resp, err := c.QuickAdd(ctx, &todosv1.QuickAddRequest{
		Text:  "Water plants #Garden @green p2 !2026-06-01 every thursday",
		Today: "2026-05-08",
	})
	require.NoError(t, err)
	task := resp.Task
	assert.Equal(t, "Water plants", task.Title)
	assert.Equal(t, int32(3), task.Priority)
	assert.Equal(t, "2026-05-14", task.DueDate)
	assert.Equal(t, "2026-06-01", task.Deadline)
	assert.Equal(t, "every thursday", task.Recur)
	assert.NotEmpty(t, task.ProjectId)
	assert.Len(t, task.LabelIds, 1)

	// A second add reuses the project and label, whatever their case.
	again, err := c.QuickAdd(ctx, &todosv1.QuickAddRequest{Text: "Prune #garden @GREEN"})
	require.NoError(t, err)
	assert.Equal(t, task.ProjectId, again.Task.ProjectId)
	assert.Equal(t, task.LabelIds, again.Task.LabelIds)

	projects, err := c.ListProjects(ctx, &todosv1.ListProjectsRequest{})
	require.NoError(t, err)
	assert.Len(t, projects.Projects, 1)
}

func TestQuickAdd_Invalid(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()

	_, err := c.QuickAdd(ctx, &todosv1.QuickAddRequest{Text: "#inbox @x p1"})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.QuickAdd(ctx, &todosv1.QuickAddRequest{Text: "x", Today: "soon"})
	requireCode(t, err, connect.CodeInvalidArgument)

	// Nothing was created for the rejected text.
	projects, err := c.ListProjects(ctx, &todosv1.ListProjectsRequest{})
	require.NoError(t, err)
	assert.Empty(t, projects.Projects)
}

func TestParseQuickAdd_PreviewStoresNothing(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()

	resp, err := c.ParseQuickAdd(ctx, &todosv1.ParseQuickAddRequest{
		Text:  "Call mum #family @phone p1 !friday every 2 days",
		Today: "2026-05-08",
	})
	require.NoError(t, err)
	assert.Equal(t, "Call mum", resp.Title)
	assert.Equal(t, "family", resp.Project)
	assert.Equal(t, []string{"phone"}, resp.Labels)
	assert.Equal(t, int32(4), resp.Priority)
	assert.Equal(t, "every 2 days", resp.Recur)
	assert.Equal(t, "2026-05-10", resp.DueDate)
	assert.Equal(t, "2026-05-15", resp.Deadline)

	projects, err := c.ListProjects(ctx, &todosv1.ListProjectsRequest{})
	require.NoError(t, err)
	assert.Empty(t, projects.Projects)

	_, err = c.ParseQuickAdd(ctx, &todosv1.ParseQuickAddRequest{Text: "x", Today: "soon"})
	requireCode(t, err, connect.CodeInvalidArgument)
}

func TestCreateTask_DeadlineAndRecur(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()

	created, err := c.CreateTask(ctx, &todosv1.CreateTaskRequest{
		Title: "Stretch", Deadline: "2026-06-01", Recur: "every 3 days",
	})
	require.NoError(t, err)
	assert.Equal(t, "2026-06-01", created.Task.Deadline)
	assert.Equal(t, "every 3 days", created.Task.Recur)

	updated, err := c.UpdateTask(ctx, &todosv1.UpdateTaskRequest{
		Id: created.Task.Id, Title: "Stretch",
	})
	require.NoError(t, err)
	assert.Empty(t, updated.Task.Deadline)
	assert.Empty(t, updated.Task.Recur)

	_, err = c.CreateTask(ctx, &todosv1.CreateTaskRequest{Title: "x", Recur: "sometimes"})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.CreateTask(ctx, &todosv1.CreateTaskRequest{Title: "x", Deadline: "soon"})
	requireCode(t, err, connect.CodeInvalidArgument)
}

func TestSetTaskDone_RecurringOpensNextOccurrence(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()

	lab, err := c.CreateLabel(ctx, &todosv1.CreateLabelRequest{Name: "home"})
	require.NoError(t, err)
	proj, err := c.CreateProject(ctx, &todosv1.CreateProjectRequest{Name: "Chores"})
	require.NoError(t, err)
	created, err := c.CreateTask(ctx, &todosv1.CreateTaskRequest{
		Title: "Bins", Recur: "every 7 days", ProjectId: proj.Project.Id,
		LabelIds: []string{lab.Label.Id}, Priority: 2,
	})
	require.NoError(t, err)

	for range 2 { // completing twice spawns only once
		_, err = c.SetTaskDone(
			ctx, &todosv1.SetTaskDoneRequest{Id: created.Task.Id, Done: true},
		)
		require.NoError(t, err)
	}

	open, err := c.ListTasks(ctx, &todosv1.ListTasksRequest{})
	require.NoError(t, err)
	require.Len(t, open.Tasks, 1)
	next := open.Tasks[0]
	assert.NotEqual(t, created.Task.Id, next.Id)
	assert.Equal(t, "Bins", next.Title)
	assert.Equal(t, date(7), next.DueDate)
	assert.Equal(t, "every 7 days", next.Recur)
	assert.Equal(t, proj.Project.Id, next.ProjectId)
	assert.Equal(t, []string{lab.Label.Id}, next.LabelIds)
	assert.Equal(t, int32(2), next.Priority)
}

func postQuickAdd(t *testing.T, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, target, strings.NewReader(body),
	)
	rec := httptest.NewRecorder()
	getRoutes().ServeHTTP(rec, req)
	return rec
}

func TestQuickAddEndpoint(t *testing.T) {
	c := newClient(t)

	rec := postQuickAdd(t, "/todos/quickadd?today=2026-05-08", "Buy milk @shop tomorrow\n")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, "Buy milk\n", rec.Body.String())

	tasks, err := c.ListTasks(t.Context(), &todosv1.ListTasksRequest{})
	require.NoError(t, err)
	require.Len(t, tasks.Tasks, 1)
	assert.Equal(t, "2026-05-09", tasks.Tasks[0].DueDate)

	rec = postQuickAdd(t, "/todos/quickadd", "@only p1")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	rec = postQuickAdd(t, "/todos/quickadd?today=soon", "x")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	rec = postQuickAdd(t, "/todos/quickadd", strings.Repeat("a", 5000))
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
}
