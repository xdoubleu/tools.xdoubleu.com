package rpc

import (
	"context"
	"log/slog"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/factory/api/inbound/present"
	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/apps/factory/api/internal/services"
	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
)

// Deps is what the Connect handlers and the MCP tools share.
type Deps struct {
	Services *services.Services
	Logger   *slog.Logger
	// HeartbeatHold is how long a runner's Heartbeat or ClaimJob is held open.
	HeartbeatHold time.Duration
	// StepUp checks the recent sign-in that creating a runner needs.
	StepUp StepUp
	// Monitor reads the monitoring page's sources.
	Monitor *services.Monitor
	// WebDir is the served web app, which holds the runner downloads.
	WebDir string
}

// Present converts task data for the proto DTOs.
func (f *Deps) Present() present.Presenter {
	return present.Presenter{Labels: f.Services.Accounts}
}

type taskConnectHandler struct {
	app *Deps
}

var _ factoryv1connect.TaskServiceHandler = (*taskConnectHandler)(nil)

const appName = "factory"

// adminFrom is actorFrom for a call that changes the factory's setup.
func adminFrom(ctx context.Context) (domain.Actor, error) {
	actor, err := actorFrom(ctx)
	if err == nil && !actor.Admin {
		err = connect.NewError(
			connect.CodePermissionDenied, "factory admin access required",
		)
	}
	return actor, err
}

// actorFrom derives the actor from the request: anyone without the factory app
// is denied, and the auth channel decides whether the actor is a
// browser session. A request with no recorded channel is not a browser.
func actorFrom(ctx context.Context) (domain.Actor, error) {
	user := contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
	if user == nil {
		return domain.Actor{}, connect.NewError(
			connect.CodeUnauthenticated, "user not authenticated",
		)
	}
	if user.Role == shareddomain.RoleAgent || !user.CanOpen(appName) {
		return domain.Actor{}, connect.NewError(
			connect.CodePermissionDenied, "factory access required",
		)
	}
	channel := contexttools.GetValue[string](ctx, constants.AuthChannelContextKey)
	return domain.Actor{
		Kind:    domain.ActorHuman,
		ID:      user.ID,
		Browser: channel != nil && *channel == constants.ChannelBrowser,
		Admin:   user.CanManage(appName),
		Via:     "",
	}, nil
}

// statusFromProto maps an unknown or unspecified status to "", which the
// service rejects.
func statusFromProto(s factoryv1.TaskStatus) domain.Status {
	switch s {
	case factoryv1.TaskStatus_TASK_STATUS_BACKLOG:
		return domain.StatusBacklog
	case factoryv1.TaskStatus_TASK_STATUS_WAITING:
		return domain.StatusWaiting
	case factoryv1.TaskStatus_TASK_STATUS_READY:
		return domain.StatusReady
	case factoryv1.TaskStatus_TASK_STATUS_IN_PROGRESS:
		return domain.StatusInProgress
	case factoryv1.TaskStatus_TASK_STATUS_IN_REVIEW:
		return domain.StatusInReview
	case factoryv1.TaskStatus_TASK_STATUS_NEEDS_YOU:
		return domain.StatusNeedsYou
	case factoryv1.TaskStatus_TASK_STATUS_DONE:
		return domain.StatusDone
	case factoryv1.TaskStatus_TASK_STATUS_TESTING:
		return domain.StatusTesting
	case factoryv1.TaskStatus_TASK_STATUS_UNSPECIFIED:
		return ""
	}
	return ""
}

// waitFromProto maps the wait of a move request; nil when it has none.
func waitFromProto(w *factoryv1.WaitParams) *services.WaitInput {
	if w == nil {
		return nil
	}
	kind := domain.WaitKind("")
	switch w.Kind {
	case factoryv1.WaitKind_WAIT_KIND_TASKS:
		kind = domain.WaitTasks
	case factoryv1.WaitKind_WAIT_KIND_DEPLOY:
		kind = domain.WaitDeploy
	case factoryv1.WaitKind_WAIT_KIND_OWNER:
		kind = domain.WaitOwner
	case factoryv1.WaitKind_WAIT_KIND_PULL_REQUEST:
		kind = domain.WaitPullRequest
	case factoryv1.WaitKind_WAIT_KIND_UNSPECIFIED:
	}
	return &services.WaitInput{
		Kind: kind, TaskRefs: w.TaskIds, Text: w.Text, ReviewAt: w.ReviewAt,
	}
}

// priorityFromProto maps unspecified to "", which the service defaults on
// create, and an unknown value to one the service rejects.
func priorityFromProto(p factoryv1.TaskPriority) domain.Priority {
	switch p {
	case factoryv1.TaskPriority_TASK_PRIORITY_P0:
		return domain.PriorityP0
	case factoryv1.TaskPriority_TASK_PRIORITY_P1:
		return domain.PriorityP1
	case factoryv1.TaskPriority_TASK_PRIORITY_P2:
		return domain.PriorityP2
	case factoryv1.TaskPriority_TASK_PRIORITY_UNSPECIFIED:
		return ""
	}
	return domain.PriorityInvalid
}

func (h *taskConnectHandler) ListTasks(
	ctx context.Context,
	req *factoryv1.ListTasksRequest,
) (*factoryv1.ListTasksResponse, error) {
	actor, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	board, err := h.app.Services.Board.ListTasks(ctx, actor, domain.TaskFilter{
		Query: "", Status: statusFromProto(req.Status), RepoID: nil, Label: "",
		Signal: req.Signal,
	})
	if err != nil {
		return nil, present.MapError(err)
	}
	limited := ""
	if board.LimitedUntil != nil {
		limited = board.LimitedUntil.UTC().Format(time.RFC3339)
	}
	return &factoryv1.ListTasksResponse{
		Tasks: h.app.Present().Tasks(ctx, board.Tasks), PickupPaused: board.PickupPaused,
		ClaudeLimitedUntil: limited, QueueStalled: board.QueueStalled,
		//nolint:gosec // a small count
		LingeringPullRequests: int32(len(board.LingeringGate)),
		LingeringPulls:        present.LingeringPulls(board.LingeringGate),
		TaskJobs:              present.TaskJobs(board.TaskJobs),
	}, nil
}

func (h *taskConnectHandler) GetTask(
	ctx context.Context,
	req *factoryv1.GetTaskRequest,
) (*factoryv1.GetTaskResponse, error) {
	actor, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	detail, err := h.app.Services.Board.GetTask(ctx, actor, req.Id)
	if err != nil {
		return nil, present.MapError(err)
	}
	return h.app.Present().Detail(ctx, detail), nil
}

func (h *taskConnectHandler) CreateTask(
	ctx context.Context,
	req *factoryv1.CreateTaskRequest,
) (*factoryv1.CreateTaskResponse, error) {
	actor, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	repoID, err := present.ParseID(req.RepoId)
	if err != nil {
		return nil, err
	}
	task, err := h.app.Services.Board.CreateTask(ctx, actor, repoID, services.TaskInput{
		Title:    req.Title,
		Body:     req.Body,
		Priority: priorityFromProto(req.Priority),
		Labels:   req.Labels,
		Status:   statusFromProto(req.Status),
	})
	if err != nil {
		return nil, present.MapError(err)
	}
	return &factoryv1.CreateTaskResponse{Task: h.app.Present().Task(ctx, task)}, nil
}

func (h *taskConnectHandler) UpdateTask(
	ctx context.Context,
	req *factoryv1.UpdateTaskRequest,
) (*factoryv1.UpdateTaskResponse, error) {
	actor, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	priority := priorityFromProto(req.Priority)
	task, err := h.app.Services.Board.UpdateTask(ctx, actor, req.Id, services.TaskPatch{
		Title:        &req.Title,
		Body:         &req.Body,
		Priority:     &priority,
		Labels:       &req.Labels,
		AddLabels:    nil,
		RemoveLabels: nil,
	})
	if err != nil {
		return nil, present.MapError(err)
	}
	return &factoryv1.UpdateTaskResponse{Task: h.app.Present().Task(ctx, task)}, nil
}

func (h *taskConnectHandler) MoveTask(
	ctx context.Context,
	req *factoryv1.MoveTaskRequest,
) (*factoryv1.MoveTaskResponse, error) {
	actor, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	task, err := h.app.Services.Board.MoveTask(
		ctx, actor, req.Id, statusFromProto(req.Status), waitFromProto(req.Wait))
	if err != nil {
		return nil, present.MapError(err)
	}
	return &factoryv1.MoveTaskResponse{Task: h.app.Present().Task(ctx, task)}, nil
}

func (h *taskConnectHandler) AddComment(
	ctx context.Context,
	req *factoryv1.AddCommentRequest,
) (*factoryv1.AddCommentResponse, error) {
	actor, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	comment, err := h.app.Services.Board.AddComment(ctx, actor, req.TaskId, req.Body)
	if err != nil {
		return nil, present.MapError(err)
	}
	return &factoryv1.AddCommentResponse{
		Comment: h.app.Present().Comment(ctx, comment),
	}, nil
}

// taskID resolves a task reference from a request.
func (f *Deps) taskID(ctx context.Context, ref string) (uuid.UUID, error) {
	id, err := f.Services.Tasks.Resolve(ctx, ref)
	if err != nil {
		return uuid.Nil, present.MapError(err)
	}
	return id, nil
}
