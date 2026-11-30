package todos_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	todosv1 "tools.xdoubleu.com/gen/todos/v1"
	"tools.xdoubleu.com/gen/todos/v1/todosv1connect"
)

func newClient(t *testing.T) todosv1connect.TodosServiceClient {
	t.Helper()
	ts := httptest.NewServer(getRoutes())
	t.Cleanup(ts.Close)
	t.Cleanup(func() {
		_, err := testDB.Exec(
			context.Background(),
			"DELETE FROM todos.tasks WHERE owner_user_id = $1", userID,
		)
		require.NoError(t, err)
		for _, table := range []string{"projects", "labels"} {
			_, err = testDB.Exec(
				context.Background(),
				"DELETE FROM todos."+table+" WHERE owner_user_id = $1", userID,
			)
			require.NoError(t, err)
		}
	})
	return todosv1connect.NewTodosServiceClient(
		connect.NewClient(connecthttp.NewTransport(
			http.DefaultClient,
			ts.URL,
			connecthttp.WithReadMaxBytes(0),
		)),
	)
}

func requireCode(t *testing.T, err error, code connect.Code) {
	t.Helper()
	require.Error(t, err)
	assert.Equal(t, code, connect.CodeOf(err))
}

func date(offsetDays int) string {
	return time.Now().UTC().AddDate(0, 0, offsetDays).Format(time.DateOnly)
}

// otherUsersRows inserts a project, label and task owned by another user.
type otherRows struct{ project, label, task string }

func otherUsersRows(t *testing.T) otherRows {
	t.Helper()
	var project, label, task string
	ctx := context.Background()
	require.NoError(t, testDB.QueryRow(ctx,
		`INSERT INTO todos.projects (owner_user_id, name) VALUES ($1, 'p')
		RETURNING id::text`, otherUserID).Scan(&project))
	require.NoError(t, testDB.QueryRow(ctx,
		`INSERT INTO todos.labels (owner_user_id, name) VALUES ($1, 'l')
		RETURNING id::text`, otherUserID).Scan(&label))
	require.NoError(t, testDB.QueryRow(ctx,
		`INSERT INTO todos.tasks (owner_user_id, title) VALUES ($1, 't')
		RETURNING id::text`, otherUserID).Scan(&task))
	t.Cleanup(func() {
		for _, table := range []string{"tasks", "projects", "labels"} {
			_, err := testDB.Exec(
				ctx, "DELETE FROM todos."+table+" WHERE owner_user_id = $1", otherUserID,
			)
			require.NoError(t, err)
		}
	})
	return otherRows{project: project, label: label, task: task}
}

func TestTaskLifecycle(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()

	proj, err := c.CreateProject(ctx, &todosv1.CreateProjectRequest{Name: "Home"})
	require.NoError(t, err)
	lab, err := c.CreateLabel(ctx, &todosv1.CreateLabelRequest{Name: "errand"})
	require.NoError(t, err)

	created, err := c.CreateTask(ctx, &todosv1.CreateTaskRequest{
		Title:       "  Buy milk ",
		Description: "2 litres",
		ProjectId:   proj.Project.Id,
		DueDate:     date(0),
		Priority:    3,
		LabelIds:    []string{lab.Label.Id, lab.Label.Id},
	})
	require.NoError(t, err)
	task := created.Task
	assert.Equal(t, "Buy milk", task.Title)
	assert.Equal(t, proj.Project.Id, task.ProjectId)
	assert.Equal(t, date(0), task.DueDate)
	assert.Equal(t, int32(3), task.Priority)
	assert.Equal(t, []string{lab.Label.Id}, task.LabelIds)
	assert.False(t, task.Done)

	got, err := c.GetTask(ctx, &todosv1.GetTaskRequest{Id: task.Id})
	require.NoError(t, err)
	assert.Equal(t, task.Title, got.Task.Title)

	updated, err := c.UpdateTask(ctx, &todosv1.UpdateTaskRequest{
		Id:    task.Id,
		Title: "Buy oat milk",
	})
	require.NoError(t, err)
	assert.Equal(t, "Buy oat milk", updated.Task.Title)
	assert.Empty(t, updated.Task.ProjectId)
	assert.Empty(t, updated.Task.DueDate)
	assert.Empty(t, updated.Task.LabelIds)
	assert.Zero(t, updated.Task.Priority)

	done, err := c.SetTaskDone(ctx, &todosv1.SetTaskDoneRequest{Id: task.Id, Done: true})
	require.NoError(t, err)
	assert.True(t, done.Task.Done)
	again, err := c.SetTaskDone(ctx, &todosv1.SetTaskDoneRequest{Id: task.Id, Done: true})
	require.NoError(t, err)
	assert.True(t, again.Task.Done)

	reopened, err := c.SetTaskDone(ctx, &todosv1.SetTaskDoneRequest{Id: task.Id})
	require.NoError(t, err)
	assert.False(t, reopened.Task.Done)

	_, err = c.DeleteTask(ctx, &todosv1.DeleteTaskRequest{Id: task.Id})
	require.NoError(t, err)
	_, err = c.GetTask(ctx, &todosv1.GetTaskRequest{Id: task.Id})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.DeleteTask(ctx, &todosv1.DeleteTaskRequest{Id: task.Id})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.UpdateTask(ctx, &todosv1.UpdateTaskRequest{Id: task.Id, Title: "x"})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.SetTaskDone(ctx, &todosv1.SetTaskDoneRequest{Id: task.Id})
	requireCode(t, err, connect.CodeNotFound)
}

func TestCreateTask_ClientIDIsIdempotent(t *testing.T) {
	c := newClient(t)
	id := uuid.NewString()
	req := &todosv1.CreateTaskRequest{Id: id, Title: "once"}

	first, err := c.CreateTask(t.Context(), req)
	require.NoError(t, err)
	second, err := c.CreateTask(t.Context(), req)
	require.NoError(t, err)
	assert.Equal(t, first.Task.Id, second.Task.Id)

	list, err := c.ListTasks(t.Context(), &todosv1.ListTasksRequest{})
	require.NoError(t, err)
	assert.Len(t, list.Tasks, 1)
}

func TestCreateTask_Invalid(t *testing.T) {
	c := newClient(t)
	valid := uuid.NewString()
	cases := map[string]*todosv1.CreateTaskRequest{
		"empty title":      {Title: "  "},
		"long title":       {Title: string(make([]rune, 501))},
		"bad priority":     {Title: "x", Priority: 5},
		"negative":         {Title: "x", Priority: -1},
		"bad project id":   {Title: "x", ProjectId: "nope"},
		"bad label id":     {Title: "x", LabelIds: []string{"nope"}},
		"bad due date":     {Title: "x", DueDate: "tomorrow"},
		"bad client id":    {Title: "x", Id: "nope"},
		"long description": {Title: "x", Description: string(make([]rune, 10001))},
	}
	for name, req := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := c.CreateTask(t.Context(), req)
			requireCode(t, err, connect.CodeInvalidArgument)
		})
	}

	_, err := c.CreateTask(t.Context(), &todosv1.CreateTaskRequest{
		Title: "x", ProjectId: valid,
	})
	requireCode(t, err, connect.CodeNotFound)
}

func TestTasks_OtherUsersRowsAreInvisible(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()
	rows := otherUsersRows(t)
	project, label, task := rows.project, rows.label, rows.task

	_, err := c.GetTask(ctx, &todosv1.GetTaskRequest{Id: task})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.CreateTask(ctx, &todosv1.CreateTaskRequest{Title: "x", ProjectId: project})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.CreateTask(ctx, &todosv1.CreateTaskRequest{
		Title: "x", LabelIds: []string{label},
	})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.CreateTask(ctx, &todosv1.CreateTaskRequest{Id: task, Title: "x"})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.UpdateProject(ctx, &todosv1.UpdateProjectRequest{Id: project, Name: "x"})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.DeleteProject(ctx, &todosv1.DeleteProjectRequest{Id: project})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.UpdateLabel(ctx, &todosv1.UpdateLabelRequest{Id: label, Name: "x"})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.DeleteLabel(ctx, &todosv1.DeleteLabelRequest{Id: label})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.CreateProject(ctx, &todosv1.CreateProjectRequest{Id: project, Name: "x"})
	requireCode(t, err, connect.CodeNotFound)

	_, err = c.CreateSubtask(ctx, &todosv1.CreateSubtaskRequest{TaskId: task, Title: "x"})
	requireCode(t, err, connect.CodeNotFound)

	projects, err := c.ListProjects(ctx, &todosv1.ListProjectsRequest{})
	require.NoError(t, err)
	assert.Empty(t, projects.Projects)
	labels, err := c.ListLabels(ctx, &todosv1.ListLabelsRequest{})
	require.NoError(t, err)
	assert.Empty(t, labels.Labels)
	tasks, err := c.ListTasks(ctx, &todosv1.ListTasksRequest{})
	require.NoError(t, err)
	assert.Empty(t, tasks.Tasks)
}

func TestListTasks_Views(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()

	proj, err := c.CreateProject(ctx, &todosv1.CreateProjectRequest{Name: "Work"})
	require.NoError(t, err)
	lab, err := c.CreateLabel(ctx, &todosv1.CreateLabelRequest{Name: "urgent"})
	require.NoError(t, err)

	create := func(req *todosv1.CreateTaskRequest) string {
		resp, cerr := c.CreateTask(ctx, req)
		require.NoError(t, cerr)
		return resp.Task.Id
	}
	inbox := create(&todosv1.CreateTaskRequest{Title: "inbox"})
	overdue := create(&todosv1.CreateTaskRequest{
		Title: "overdue", ProjectId: proj.Project.Id, DueDate: date(-2),
	})
	today := create(&todosv1.CreateTaskRequest{
		Title: "today", DueDate: date(0), Priority: 4, LabelIds: []string{lab.Label.Id},
	})
	later := create(&todosv1.CreateTaskRequest{Title: "later", DueDate: date(3)})
	finished := create(&todosv1.CreateTaskRequest{Title: "finished"})
	_, err = c.SetTaskDone(ctx, &todosv1.SetTaskDoneRequest{Id: finished, Done: true})
	require.NoError(t, err)

	ids := func(req *todosv1.ListTasksRequest) []string {
		resp, lerr := c.ListTasks(ctx, req)
		require.NoError(t, lerr)
		out := make([]string, len(resp.Tasks))
		for i, task := range resp.Tasks {
			out[i] = task.Id
		}
		return out
	}

	assert.Equal(t,
		[]string{today, overdue, later, inbox}, ids(&todosv1.ListTasksRequest{}))
	assert.ElementsMatch(t,
		[]string{inbox, today, later},
		ids(&todosv1.ListTasksRequest{View: todosv1.TaskView_TASK_VIEW_INBOX}))
	assert.Equal(t, []string{today, overdue},
		ids(&todosv1.ListTasksRequest{View: todosv1.TaskView_TASK_VIEW_TODAY}))
	assert.Equal(t, []string{later},
		ids(&todosv1.ListTasksRequest{View: todosv1.TaskView_TASK_VIEW_UPCOMING}))
	assert.Equal(t, []string{finished},
		ids(&todosv1.ListTasksRequest{View: todosv1.TaskView_TASK_VIEW_DONE}))
	assert.Equal(t, []string{overdue},
		ids(&todosv1.ListTasksRequest{ProjectId: proj.Project.Id}))
	assert.Equal(t, []string{today},
		ids(&todosv1.ListTasksRequest{LabelId: lab.Label.Id}))

	// The caller's local date moves the Today/Upcoming boundary.
	assert.ElementsMatch(t, []string{today, overdue, later},
		ids(&todosv1.ListTasksRequest{
			View: todosv1.TaskView_TASK_VIEW_TODAY, Today: date(3),
		}))

	_, err = c.ListTasks(ctx, &todosv1.ListTasksRequest{View: 99})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.ListTasks(ctx, &todosv1.ListTasksRequest{ProjectId: "x"})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.ListTasks(ctx, &todosv1.ListTasksRequest{LabelId: "x"})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.ListTasks(ctx, &todosv1.ListTasksRequest{Today: "x"})
	requireCode(t, err, connect.CodeInvalidArgument)
}

func TestSubtasks(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()
	task, err := c.CreateTask(ctx, &todosv1.CreateTaskRequest{Title: "parent"})
	require.NoError(t, err)

	id := uuid.NewString()
	req := &todosv1.CreateSubtaskRequest{TaskId: task.Task.Id, Title: "step", Id: id}
	sub, err := c.CreateSubtask(ctx, req)
	require.NoError(t, err)
	assert.Equal(t, id, sub.Subtask.Id)
	replay, err := c.CreateSubtask(ctx, req)
	require.NoError(t, err)
	assert.Equal(t, id, replay.Subtask.Id)

	upd, err := c.UpdateSubtask(ctx, &todosv1.UpdateSubtaskRequest{
		Id: id, Title: "renamed", Done: true,
	})
	require.NoError(t, err)
	assert.True(t, upd.Subtask.Done)

	got, err := c.GetTask(ctx, &todosv1.GetTaskRequest{Id: task.Task.Id})
	require.NoError(t, err)
	require.Len(t, got.Task.Subtasks, 1)
	assert.Equal(t, "renamed", got.Task.Subtasks[0].Title)

	_, err = c.UpdateSubtask(ctx, &todosv1.UpdateSubtaskRequest{Id: id})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.CreateSubtask(ctx, &todosv1.CreateSubtaskRequest{
		TaskId: uuid.NewString(), Title: "x",
	})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.CreateSubtask(ctx, &todosv1.CreateSubtaskRequest{TaskId: "x", Title: "x"})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.UpdateSubtask(ctx, &todosv1.UpdateSubtaskRequest{Id: "x", Title: "x"})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.UpdateSubtask(ctx, &todosv1.UpdateSubtaskRequest{
		Id: uuid.NewString(), Title: "x",
	})
	requireCode(t, err, connect.CodeNotFound)

	_, err = c.DeleteSubtask(ctx, &todosv1.DeleteSubtaskRequest{Id: id})
	require.NoError(t, err)
	_, err = c.DeleteSubtask(ctx, &todosv1.DeleteSubtaskRequest{Id: id})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.DeleteSubtask(ctx, &todosv1.DeleteSubtaskRequest{Id: "x"})
	requireCode(t, err, connect.CodeInvalidArgument)

	// Deleting a task removes its subtasks.
	_, err = c.CreateSubtask(ctx, &todosv1.CreateSubtaskRequest{
		TaskId: task.Task.Id, Title: "again",
	})
	require.NoError(t, err)
	_, err = c.DeleteTask(ctx, &todosv1.DeleteTaskRequest{Id: task.Task.Id})
	require.NoError(t, err)
	var n int
	require.NoError(t, testDB.QueryRow(
		context.Background(), "SELECT count(*) FROM todos.subtasks",
	).Scan(&n))
	assert.Zero(t, n)
}

func TestProjects(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()

	b, err := c.CreateProject(ctx, &todosv1.CreateProjectRequest{Name: "b", Color: "red"})
	require.NoError(t, err)
	_, err = c.CreateProject(ctx, &todosv1.CreateProjectRequest{Name: "A"})
	require.NoError(t, err)

	list, err := c.ListProjects(ctx, &todosv1.ListProjectsRequest{})
	require.NoError(t, err)
	require.Len(t, list.Projects, 2)
	assert.Equal(t, "A", list.Projects[0].Name)

	upd, err := c.UpdateProject(ctx, &todosv1.UpdateProjectRequest{
		Id: b.Project.Id, Name: "c", Color: "blue",
	})
	require.NoError(t, err)
	assert.Equal(t, "blue", upd.Project.Color)

	task, err := c.CreateTask(ctx, &todosv1.CreateTaskRequest{
		Title: "t", ProjectId: b.Project.Id,
	})
	require.NoError(t, err)
	_, err = c.DeleteProject(ctx, &todosv1.DeleteProjectRequest{Id: b.Project.Id})
	require.NoError(t, err)
	got, err := c.GetTask(ctx, &todosv1.GetTaskRequest{Id: task.Task.Id})
	require.NoError(t, err)
	assert.Empty(t, got.Task.ProjectId)

	_, err = c.CreateProject(ctx, &todosv1.CreateProjectRequest{Name: " "})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.CreateProject(ctx, &todosv1.CreateProjectRequest{
		Name: "x", Color: string(make([]rune, 33)),
	})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.CreateProject(ctx, &todosv1.CreateProjectRequest{Name: "x", Id: "x"})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.UpdateProject(ctx, &todosv1.UpdateProjectRequest{Id: "x", Name: "x"})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.DeleteProject(ctx, &todosv1.DeleteProjectRequest{Id: "x"})
	requireCode(t, err, connect.CodeInvalidArgument)
}

func TestLabels(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()

	a, err := c.CreateLabel(ctx, &todosv1.CreateLabelRequest{Name: "Home"})
	require.NoError(t, err)
	_, err = c.CreateLabel(ctx, &todosv1.CreateLabelRequest{Name: "home"})
	requireCode(t, err, connect.CodeAlreadyExists)

	upd, err := c.UpdateLabel(ctx, &todosv1.UpdateLabelRequest{
		Id: a.Label.Id, Name: "Work", Color: "green",
	})
	require.NoError(t, err)
	assert.Equal(t, "Work", upd.Label.Name)

	list, err := c.ListLabels(ctx, &todosv1.ListLabelsRequest{})
	require.NoError(t, err)
	assert.Len(t, list.Labels, 1)

	task, err := c.CreateTask(ctx, &todosv1.CreateTaskRequest{
		Title: "t", LabelIds: []string{a.Label.Id},
	})
	require.NoError(t, err)
	_, err = c.DeleteLabel(ctx, &todosv1.DeleteLabelRequest{Id: a.Label.Id})
	require.NoError(t, err)
	got, err := c.GetTask(ctx, &todosv1.GetTaskRequest{Id: task.Task.Id})
	require.NoError(t, err)
	assert.Empty(t, got.Task.LabelIds)

	_, err = c.CreateLabel(ctx, &todosv1.CreateLabelRequest{Name: ""})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.CreateLabel(ctx, &todosv1.CreateLabelRequest{Name: "x", Id: "x"})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.UpdateLabel(ctx, &todosv1.UpdateLabelRequest{Id: "x", Name: "x"})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.DeleteLabel(ctx, &todosv1.DeleteLabelRequest{Id: "x"})
	requireCode(t, err, connect.CodeInvalidArgument)
}

func TestTaskIDValidation(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()
	_, err := c.GetTask(ctx, &todosv1.GetTaskRequest{Id: "x"})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.UpdateTask(ctx, &todosv1.UpdateTaskRequest{Id: "x", Title: "t"})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.UpdateTask(ctx, &todosv1.UpdateTaskRequest{
		Id: uuid.NewString(), Title: "t", DueDate: "x",
	})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.SetTaskDone(ctx, &todosv1.SetTaskDoneRequest{Id: "x"})
	requireCode(t, err, connect.CodeInvalidArgument)
	_, err = c.DeleteTask(ctx, &todosv1.DeleteTaskRequest{Id: "x"})
	requireCode(t, err, connect.CodeInvalidArgument)
}
