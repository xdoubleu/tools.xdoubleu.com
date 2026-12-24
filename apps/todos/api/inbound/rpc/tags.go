package rpc

import (
	"context"

	"tools.xdoubleu.com/apps/todos/api/inbound/protomap"
	todosv1 "tools.xdoubleu.com/gen/todos/v1"
	"tools.xdoubleu.com/platform/api/connecttools"
)

func (h *Handler) ListProjects(
	ctx context.Context,
	_ *todosv1.ListProjectsRequest,
) (*todosv1.ListProjectsResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	projects, err := h.todos.ListProjects(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	pb := make([]*todosv1.Project, len(projects))
	for i, p := range projects {
		pb[i] = protomap.Project(p)
	}
	return &todosv1.ListProjectsResponse{Projects: pb}, nil
}

func (h *Handler) CreateProject(
	ctx context.Context,
	req *todosv1.CreateProjectRequest,
) (*todosv1.CreateProjectResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := connecttools.ParseClientID(req.Id)
	if err != nil {
		return nil, err
	}
	p, err := h.todos.CreateProject(ctx, userID, id, req.Name, req.Color)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.CreateProjectResponse{
		Project: protomap.Project(p),
	}, nil
}

func (h *Handler) UpdateProject(
	ctx context.Context,
	req *todosv1.UpdateProjectRequest,
) (*todosv1.UpdateProjectResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := protomap.ParseID("project ID", req.Id)
	if err != nil {
		return nil, err
	}
	p, err := h.todos.UpdateProject(ctx, userID, id, req.Name, req.Color)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.UpdateProjectResponse{
		Project: protomap.Project(p),
	}, nil
}

func (h *Handler) DeleteProject(
	ctx context.Context,
	req *todosv1.DeleteProjectRequest,
) (*todosv1.DeleteProjectResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := protomap.ParseID("project ID", req.Id)
	if err != nil {
		return nil, err
	}
	if err = h.todos.DeleteProject(ctx, userID, id); err != nil {
		return nil, mapError(err)
	}
	return &todosv1.DeleteProjectResponse{}, nil
}

func (h *Handler) ListLabels(
	ctx context.Context,
	_ *todosv1.ListLabelsRequest,
) (*todosv1.ListLabelsResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	labels, err := h.todos.ListLabels(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	pb := make([]*todosv1.Label, len(labels))
	for i, l := range labels {
		pb[i] = protomap.Label(l)
	}
	return &todosv1.ListLabelsResponse{Labels: pb}, nil
}

func (h *Handler) CreateLabel(
	ctx context.Context,
	req *todosv1.CreateLabelRequest,
) (*todosv1.CreateLabelResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := connecttools.ParseClientID(req.Id)
	if err != nil {
		return nil, err
	}
	l, err := h.todos.CreateLabel(ctx, userID, id, req.Name, req.Color)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.CreateLabelResponse{
		Label: protomap.Label(l),
	}, nil
}

func (h *Handler) UpdateLabel(
	ctx context.Context,
	req *todosv1.UpdateLabelRequest,
) (*todosv1.UpdateLabelResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := protomap.ParseID("label ID", req.Id)
	if err != nil {
		return nil, err
	}
	l, err := h.todos.UpdateLabel(ctx, userID, id, req.Name, req.Color)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.UpdateLabelResponse{
		Label: protomap.Label(l),
	}, nil
}

func (h *Handler) DeleteLabel(
	ctx context.Context,
	req *todosv1.DeleteLabelRequest,
) (*todosv1.DeleteLabelResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := protomap.ParseID("label ID", req.Id)
	if err != nil {
		return nil, err
	}
	if err = h.todos.DeleteLabel(ctx, userID, id); err != nil {
		return nil, mapError(err)
	}
	return &todosv1.DeleteLabelResponse{}, nil
}
