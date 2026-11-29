// Package connect serves the TodosService RPCs.
package connect

import (
	"context"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/internal/models"
	"tools.xdoubleu.com/apps/todos/internal/services"
	todosv1 "tools.xdoubleu.com/gen/todos/v1"
	"tools.xdoubleu.com/gen/todos/v1/todosv1connect"
	"tools.xdoubleu.com/internal/connecttools"
	"tools.xdoubleu.com/internal/kit/constants"
	"tools.xdoubleu.com/internal/kit/contexttools"
	sharedmodels "tools.xdoubleu.com/internal/models"
)

const dateLayout = time.DateOnly

type Handler struct {
	todos *services.TodosService
}

func NewHandler(svc *services.TodosService) *Handler {
	return &Handler{todos: svc}
}

var _ todosv1connect.TodosServiceHandler = (*Handler)(nil)

func callerID(ctx context.Context) (string, error) {
	user := contexttools.GetValue[sharedmodels.User](ctx, constants.UserContextKey)
	if user == nil {
		return "", connect.Errorf(connect.CodeUnauthenticated, "user not authenticated")
	}
	return user.ID, nil
}

func mapError(err error) error {
	return connecttools.MapError(
		err,
		connecttools.Code(services.ErrInvalid, connect.CodeInvalidArgument),
	)
}

func parseID(field, raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, connect.Errorf(connect.CodeInvalidArgument, "invalid %s", field)
	}
	return id, nil
}

// parseOptionalID reads an optional ID; empty means none.
func parseOptionalID(field, raw string) (uuid.NullUUID, error) {
	if raw == "" {
		return uuid.NullUUID{UUID: uuid.Nil, Valid: false}, nil
	}
	id, err := parseID(field, raw)
	return uuid.NullUUID{UUID: id, Valid: err == nil}, err
}

func parseDate(field, raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil //nolint:nilnil //no date is a valid value
	}
	d, err := time.Parse(dateLayout, raw)
	if err != nil {
		return nil, connect.Errorf(
			connect.CodeInvalidArgument, "%s must be YYYY-MM-DD", field,
		)
	}
	return &d, nil
}

func taskInput(
	title, description, projectID, dueDate, deadline, recur string,
	priority int32,
	labelIDs []string,
) (models.TaskInput, error) {
	project, err := parseOptionalID("project ID", projectID)
	if err != nil {
		return models.TaskInput{}, err
	}
	due, err := parseDate("due date", dueDate)
	if err != nil {
		return models.TaskInput{}, err
	}
	dl, err := parseDate("deadline", deadline)
	if err != nil {
		return models.TaskInput{}, err
	}
	labels := make([]uuid.UUID, len(labelIDs))
	for i, raw := range labelIDs {
		if labels[i], err = parseID("label ID", raw); err != nil {
			return models.TaskInput{}, err
		}
	}
	return models.TaskInput{
		Title:       title,
		Description: description,
		ProjectID:   project,
		DueDate:     due,
		Deadline:    dl,
		RecurRule:   recur,
		Priority:    int(priority),
		LabelIDs:    labels,
	}, nil
}

func taskToProto(t models.Task) *todosv1.Task {
	subtasks := make([]*todosv1.Subtask, len(t.Subtasks))
	for i, s := range t.Subtasks {
		subtasks[i] = subtaskToProto(s)
	}
	due, deadline := formatDate(t.DueDate), formatDate(t.Deadline)
	return &todosv1.Task{
		Id:          t.ID,
		Title:       t.Title,
		Description: t.Description,
		ProjectId:   t.ProjectID,
		DueDate:     due,
		Priority:    int32(t.Priority), //nolint:gosec //bounded by MaxPriority
		Done:        t.Done,
		LabelIds:    t.LabelIDs,
		Subtasks:    subtasks,
		Deadline:    deadline,
		Recur:       services.FormatRecur(t.RecurRule),
	}
}

func formatDate(d *time.Time) string {
	if d == nil {
		return ""
	}
	return d.Format(dateLayout)
}

func subtaskToProto(s models.Subtask) *todosv1.Subtask {
	return &todosv1.Subtask{Id: s.ID, Title: s.Title, Done: s.Done}
}

func viewFromProto(v todosv1.TaskView) (models.View, bool) {
	switch v {
	case todosv1.TaskView_TASK_VIEW_UNSPECIFIED:
		return models.ViewOpen, true
	case todosv1.TaskView_TASK_VIEW_INBOX:
		return models.ViewInbox, true
	case todosv1.TaskView_TASK_VIEW_TODAY:
		return models.ViewToday, true
	case todosv1.TaskView_TASK_VIEW_UPCOMING:
		return models.ViewUpcoming, true
	case todosv1.TaskView_TASK_VIEW_DONE:
		return models.ViewDone, true
	}
	return models.ViewOpen, false
}

func (h *Handler) ListTasks(
	ctx context.Context,
	req *todosv1.ListTasksRequest,
) (*todosv1.ListTasksResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	view, ok := viewFromProto(req.View)
	if !ok {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "unknown view")
	}
	project, err := parseOptionalID("project ID", req.ProjectId)
	if err != nil {
		return nil, err
	}
	label, err := parseOptionalID("label ID", req.LabelId)
	if err != nil {
		return nil, err
	}
	today, err := parseDate("today", req.Today)
	if err != nil {
		return nil, err
	}
	f := models.TaskFilter{
		View: view, ProjectID: project, LabelID: label, Today: time.Time{},
	}
	if today != nil {
		f.Today = *today
	}

	tasks, err := h.todos.ListTasks(ctx, userID, f)
	if err != nil {
		return nil, mapError(err)
	}
	pb := make([]*todosv1.Task, len(tasks))
	for i, t := range tasks {
		pb[i] = taskToProto(t)
	}
	return &todosv1.ListTasksResponse{Tasks: pb}, nil
}

func (h *Handler) GetTask(
	ctx context.Context,
	req *todosv1.GetTaskRequest,
) (*todosv1.GetTaskResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("task ID", req.Id)
	if err != nil {
		return nil, err
	}
	t, err := h.todos.GetTask(ctx, userID, id)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.GetTaskResponse{Task: taskToProto(t)}, nil
}

func (h *Handler) CreateTask(
	ctx context.Context,
	req *todosv1.CreateTaskRequest,
) (*todosv1.CreateTaskResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := connecttools.ParseClientID(req.Id)
	if err != nil {
		return nil, err
	}
	in, err := taskInput(
		req.Title, req.Description, req.ProjectId, req.DueDate, req.Deadline,
		req.Recur, req.Priority, req.LabelIds,
	)
	if err != nil {
		return nil, err
	}
	t, err := h.todos.CreateTask(ctx, userID, id, in)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.CreateTaskResponse{Task: taskToProto(t)}, nil
}

func (h *Handler) UpdateTask(
	ctx context.Context,
	req *todosv1.UpdateTaskRequest,
) (*todosv1.UpdateTaskResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("task ID", req.Id)
	if err != nil {
		return nil, err
	}
	in, err := taskInput(
		req.Title, req.Description, req.ProjectId, req.DueDate, req.Deadline,
		req.Recur, req.Priority, req.LabelIds,
	)
	if err != nil {
		return nil, err
	}
	t, err := h.todos.UpdateTask(ctx, userID, id, in)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.UpdateTaskResponse{Task: taskToProto(t)}, nil
}

func (h *Handler) SetTaskDone(
	ctx context.Context,
	req *todosv1.SetTaskDoneRequest,
) (*todosv1.SetTaskDoneResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("task ID", req.Id)
	if err != nil {
		return nil, err
	}
	t, err := h.todos.SetTaskDone(ctx, userID, id, req.Done)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.SetTaskDoneResponse{Task: taskToProto(t)}, nil
}

func (h *Handler) DeleteTask(
	ctx context.Context,
	req *todosv1.DeleteTaskRequest,
) (*todosv1.DeleteTaskResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("task ID", req.Id)
	if err != nil {
		return nil, err
	}
	if err = h.todos.DeleteTask(ctx, userID, id); err != nil {
		return nil, mapError(err)
	}
	return &todosv1.DeleteTaskResponse{}, nil
}

func (h *Handler) CreateSubtask(
	ctx context.Context,
	req *todosv1.CreateSubtaskRequest,
) (*todosv1.CreateSubtaskResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	taskID, err := parseID("task ID", req.TaskId)
	if err != nil {
		return nil, err
	}
	id, err := connecttools.ParseClientID(req.Id)
	if err != nil {
		return nil, err
	}
	s, err := h.todos.CreateSubtask(ctx, userID, taskID, id, req.Title)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.CreateSubtaskResponse{Subtask: subtaskToProto(s)}, nil
}

func (h *Handler) UpdateSubtask(
	ctx context.Context,
	req *todosv1.UpdateSubtaskRequest,
) (*todosv1.UpdateSubtaskResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("subtask ID", req.Id)
	if err != nil {
		return nil, err
	}
	s, err := h.todos.UpdateSubtask(ctx, userID, id, req.Title, req.Done)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.UpdateSubtaskResponse{Subtask: subtaskToProto(s)}, nil
}

func (h *Handler) DeleteSubtask(
	ctx context.Context,
	req *todosv1.DeleteSubtaskRequest,
) (*todosv1.DeleteSubtaskResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("subtask ID", req.Id)
	if err != nil {
		return nil, err
	}
	if err = h.todos.DeleteSubtask(ctx, userID, id); err != nil {
		return nil, mapError(err)
	}
	return &todosv1.DeleteSubtaskResponse{}, nil
}

func (h *Handler) QuickAdd(
	ctx context.Context,
	req *todosv1.QuickAddRequest,
) (*todosv1.QuickAddResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	today, err := parseToday(req.Today)
	if err != nil {
		return nil, err
	}
	t, err := h.todos.QuickAdd(ctx, userID, req.Text, today)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.QuickAddResponse{Task: taskToProto(t)}, nil
}

func (h *Handler) ParseQuickAdd(
	ctx context.Context,
	req *todosv1.ParseQuickAddRequest,
) (*todosv1.ParseQuickAddResponse, error) {
	if _, err := callerID(ctx); err != nil {
		return nil, err
	}
	today, err := parseToday(req.Today)
	if err != nil {
		return nil, err
	}
	p := h.todos.ParseQuickAdd(req.Text, today)
	return &todosv1.ParseQuickAddResponse{
		Title:    p.Title,
		Project:  p.Project,
		Labels:   p.Labels,
		Priority: int32(p.Priority), //nolint:gosec //bounded by MaxPriority
		DueDate:  formatDate(p.Due),
		Deadline: formatDate(p.Deadline),
		Recur:    services.FormatRecur(p.RecurRule),
	}, nil
}

// parseToday reads the caller's local date; empty gives the zero time.
func parseToday(raw string) (time.Time, error) {
	d, err := parseDate("today", raw)
	if err != nil || d == nil {
		return time.Time{}, err
	}
	return *d, nil
}
