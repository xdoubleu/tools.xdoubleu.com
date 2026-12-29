// Package rpc serves the TodosService RPCs.
package rpc

import (
	"context"
	"time"

	"connectrpc.com/connect/v2"

	"tools.xdoubleu.com/apps/todos/api/inbound/protomap"
	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/apps/todos/api/internal/services"
	todosv1 "tools.xdoubleu.com/gen/todos/v1"
	"tools.xdoubleu.com/gen/todos/v1/todosv1connect"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	"tools.xdoubleu.com/platform/api/connecttools"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
)

type Handler struct {
	todos *services.TodosService
}

func NewHandler(svc *services.TodosService) *Handler {
	return &Handler{todos: svc}
}

var _ todosv1connect.TodosServiceHandler = (*Handler)(nil)

func callerID(ctx context.Context) (string, error) {
	user := contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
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

func (h *Handler) ListTasks(
	ctx context.Context,
	req *todosv1.ListTasksRequest,
) (*todosv1.ListTasksResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	view, ok := protomap.View(req.View)
	if !ok {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "unknown view")
	}
	project, err := protomap.ParseOptionalID("project ID", req.ProjectId)
	if err != nil {
		return nil, err
	}
	label, err := protomap.ParseOptionalID("label ID", req.LabelId)
	if err != nil {
		return nil, err
	}
	today, err := protomap.ParseDate("today", req.Today)
	if err != nil {
		return nil, err
	}
	f := domain.TaskFilter{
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
		pb[i] = protomap.Task(t)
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
	id, err := protomap.ParseID("task ID", req.Id)
	if err != nil {
		return nil, err
	}
	t, err := h.todos.GetTask(ctx, userID, id)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.GetTaskResponse{Task: protomap.Task(t)}, nil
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
	in, err := protomap.TaskInput(
		req.Title, req.Description, req.ProjectId, req.SectionId, req.DueDate,
		req.Deadline, req.Recur, req.Priority, req.LabelIds,
	)
	if err != nil {
		return nil, err
	}
	t, err := h.todos.CreateTask(ctx, userID, id, in)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.CreateTaskResponse{Task: protomap.Task(t)}, nil
}

func (h *Handler) UpdateTask(
	ctx context.Context,
	req *todosv1.UpdateTaskRequest,
) (*todosv1.UpdateTaskResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := protomap.ParseID("task ID", req.Id)
	if err != nil {
		return nil, err
	}
	in, err := protomap.TaskInput(
		req.Title, req.Description, req.ProjectId, req.SectionId, req.DueDate,
		req.Deadline, req.Recur, req.Priority, req.LabelIds,
	)
	if err != nil {
		return nil, err
	}
	t, err := h.todos.UpdateTask(ctx, userID, id, in)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.UpdateTaskResponse{Task: protomap.Task(t)}, nil
}

func (h *Handler) SetTaskDone(
	ctx context.Context,
	req *todosv1.SetTaskDoneRequest,
) (*todosv1.SetTaskDoneResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := protomap.ParseID("task ID", req.Id)
	if err != nil {
		return nil, err
	}
	t, err := h.todos.SetTaskDone(ctx, userID, id, req.Done)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.SetTaskDoneResponse{Task: protomap.Task(t)}, nil
}

func (h *Handler) DeleteTask(
	ctx context.Context,
	req *todosv1.DeleteTaskRequest,
) (*todosv1.DeleteTaskResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := protomap.ParseID("task ID", req.Id)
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
	taskID, err := protomap.ParseID("task ID", req.TaskId)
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
	return &todosv1.CreateSubtaskResponse{Subtask: protomap.Subtask(s)}, nil
}

func (h *Handler) UpdateSubtask(
	ctx context.Context,
	req *todosv1.UpdateSubtaskRequest,
) (*todosv1.UpdateSubtaskResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := protomap.ParseID("subtask ID", req.Id)
	if err != nil {
		return nil, err
	}
	s, err := h.todos.UpdateSubtask(ctx, userID, id, req.Title, req.Done)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.UpdateSubtaskResponse{Subtask: protomap.Subtask(s)}, nil
}

func (h *Handler) DeleteSubtask(
	ctx context.Context,
	req *todosv1.DeleteSubtaskRequest,
) (*todosv1.DeleteSubtaskResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := protomap.ParseID("subtask ID", req.Id)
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
	id, err := connecttools.ParseClientID(req.Id)
	if err != nil {
		return nil, err
	}
	t, err := h.todos.QuickAdd(ctx, userID, id, req.Text, today)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.QuickAddResponse{Task: protomap.Task(t)}, nil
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
		DueDate:  protomap.FormatDate(p.Due),
		Deadline: protomap.FormatDate(p.Deadline),
		Recur:    domain.FormatRecur(p.RecurRule),
	}, nil
}

// parseToday reads the caller's local date; empty gives the zero time.
func parseToday(raw string) (time.Time, error) {
	d, err := protomap.ParseDate("today", raw)
	if err != nil || d == nil {
		return time.Time{}, err
	}
	return *d, nil
}
