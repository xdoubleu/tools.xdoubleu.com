package local

import (
	"context"
	"time"

	factoryv1 "tools.xdoubleu.com/wardkeep/gen/factory/v1"
	"tools.xdoubleu.com/wardkeep/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/services"
)

// taskHandler serves the board's tasks; the runner-facing methods (jobs,
// routines) stay unimplemented until the local app has a runner.
type taskHandler struct {
	factoryv1connect.UnimplementedTaskServiceHandler

	svc *services.Services
	p   presenter
}

func newTaskHandler(svc *services.Services) *taskHandler {
	return &taskHandler{
		UnimplementedTaskServiceHandler: factoryv1connect.UnimplementedTaskServiceHandler{},
		svc:                             svc,
		p:                               presenter{labels: svc.Jobs},
	}
}

func (h *taskHandler) ListTasks(
	ctx context.Context,
	req *factoryv1.ListTasksRequest,
) (*factoryv1.ListTasksResponse, error) {
	board, err := h.svc.Board.ListTasks(ctx, actorFrom(ctx), models.TaskFilter{
		Query: "", Status: statusFromProto(req.Status), RepoID: nil, Label: "",
		Signal: req.Signal,
	})
	if err != nil {
		return nil, mapError(err)
	}
	limited := ""
	if board.LimitedUntil != nil {
		limited = board.LimitedUntil.UTC().Format(time.RFC3339)
	}
	return &factoryv1.ListTasksResponse{
		Tasks: h.p.tasks(ctx, board.Tasks), PickupPaused: board.PickupPaused,
		ClaudeLimitedUntil: limited, QueueStalled: board.QueueStalled,
		LingeringPullRequests: int32(board.LingeringGate), //nolint:gosec // a small count
	}, nil
}

func (h *taskHandler) GetTask(
	ctx context.Context,
	req *factoryv1.GetTaskRequest,
) (*factoryv1.GetTaskResponse, error) {
	detail, err := h.svc.Board.GetTask(ctx, actorFrom(ctx), req.Id)
	if err != nil {
		return nil, mapError(err)
	}
	return h.p.detail(ctx, detail), nil
}

func (h *taskHandler) CreateTask(
	ctx context.Context,
	req *factoryv1.CreateTaskRequest,
) (*factoryv1.CreateTaskResponse, error) {
	repoID, err := parseID(req.RepoId)
	if err != nil {
		return nil, err
	}
	task, err := h.svc.Board.CreateTask(ctx, actorFrom(ctx), repoID, services.TaskInput{
		Title:    req.Title,
		Body:     req.Body,
		Priority: priorityFromProto(req.Priority),
		Labels:   req.Labels,
		Status:   statusFromProto(req.Status),
	})
	if err != nil {
		return nil, mapError(err)
	}
	return &factoryv1.CreateTaskResponse{Task: h.p.task(ctx, task)}, nil
}

func (h *taskHandler) UpdateTask(
	ctx context.Context,
	req *factoryv1.UpdateTaskRequest,
) (*factoryv1.UpdateTaskResponse, error) {
	priority := priorityFromProto(req.Priority)
	task, err := h.svc.Board.UpdateTask(ctx, actorFrom(ctx), req.Id, services.TaskPatch{
		Title:        &req.Title,
		Body:         &req.Body,
		Priority:     &priority,
		Labels:       &req.Labels,
		AddLabels:    nil,
		RemoveLabels: nil,
	})
	if err != nil {
		return nil, mapError(err)
	}
	return &factoryv1.UpdateTaskResponse{Task: h.p.task(ctx, task)}, nil
}

func (h *taskHandler) MoveTask(
	ctx context.Context,
	req *factoryv1.MoveTaskRequest,
) (*factoryv1.MoveTaskResponse, error) {
	task, err := h.svc.Board.MoveTask(
		ctx, actorFrom(ctx), req.Id, statusFromProto(req.Status), waitFromProto(req.Wait))
	if err != nil {
		return nil, mapError(err)
	}
	return &factoryv1.MoveTaskResponse{Task: h.p.task(ctx, task)}, nil
}

func (h *taskHandler) AddComment(
	ctx context.Context,
	req *factoryv1.AddCommentRequest,
) (*factoryv1.AddCommentResponse, error) {
	comment, err := h.svc.Board.AddComment(ctx, actorFrom(ctx), req.TaskId, req.Body)
	if err != nil {
		return nil, mapError(err)
	}
	return &factoryv1.AddCommentResponse{Comment: h.p.comment(ctx, comment)}, nil
}

// repoHandler serves the repos the board files tasks under.
type repoHandler struct {
	svc *services.Services
}

func (h *repoHandler) ListRepos(
	ctx context.Context,
	_ *factoryv1.ListReposRequest,
) (*factoryv1.ListReposResponse, error) {
	repos, err := h.svc.Repos.List(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]*factoryv1.Repo, len(repos))
	for i := range repos {
		out[i] = protoRepo(&repos[i])
	}
	return &factoryv1.ListReposResponse{Repos: out}, nil
}

func (h *repoHandler) CreateRepo(
	ctx context.Context,
	req *factoryv1.CreateRepoRequest,
) (*factoryv1.CreateRepoResponse, error) {
	repo, err := h.svc.Repos.Create(ctx, actorFrom(ctx), repoInput(req.GetRepo()))
	if err != nil {
		return nil, mapError(err)
	}
	return &factoryv1.CreateRepoResponse{Repo: protoRepo(repo)}, nil
}

func (h *repoHandler) UpdateRepo(
	ctx context.Context,
	req *factoryv1.UpdateRepoRequest,
) (*factoryv1.UpdateRepoResponse, error) {
	id, err := parseID(req.GetRepo().GetId())
	if err != nil {
		return nil, err
	}
	repo, err := h.svc.Repos.Update(ctx, actorFrom(ctx), id, repoInput(req.GetRepo()))
	if err != nil {
		return nil, mapError(err)
	}
	return &factoryv1.UpdateRepoResponse{Repo: protoRepo(repo)}, nil
}

func (h *taskHandler) StopJob(
	ctx context.Context,
	req *factoryv1.StopJobRequest,
) (*factoryv1.StopJobResponse, error) {
	id, err := h.svc.Tasks.Resolve(ctx, req.TaskId)
	if err != nil {
		return nil, mapError(err)
	}
	job, err := h.svc.Jobs.Stop(ctx, actorFrom(ctx), id)
	if err != nil {
		return nil, mapError(err)
	}
	return &factoryv1.StopJobResponse{Job: protoJob(job)}, nil
}

func (h *repoHandler) ArchiveRepo(
	ctx context.Context,
	req *factoryv1.ArchiveRepoRequest,
) (*factoryv1.ArchiveRepoResponse, error) {
	id, err := parseID(req.GetId())
	if err != nil {
		return nil, err
	}
	if _, err = h.svc.Repos.Archive(ctx, actorFrom(ctx), id); err != nil {
		return nil, mapError(err)
	}
	return &factoryv1.ArchiveRepoResponse{}, nil
}
