package rpc

import (
	"context"

	"tools.xdoubleu.com/apps/todos/api/inbound/protomap"
	todosv1 "tools.xdoubleu.com/gen/todos/v1"
	"tools.xdoubleu.com/platform/api/connecttools"
)

func (h *Handler) ListSections(
	ctx context.Context,
	req *todosv1.ListSectionsRequest,
) (*todosv1.ListSectionsResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	project, err := protomap.ParseOptionalID("project ID", req.ProjectId)
	if err != nil {
		return nil, err
	}
	sections, err := h.todos.ListSections(ctx, userID, project)
	if err != nil {
		return nil, mapError(err)
	}
	pb := make([]*todosv1.Section, len(sections))
	for i, s := range sections {
		pb[i] = protomap.Section(s)
	}
	return &todosv1.ListSectionsResponse{Sections: pb}, nil
}

func (h *Handler) CreateSection(
	ctx context.Context,
	req *todosv1.CreateSectionRequest,
) (*todosv1.CreateSectionResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := connecttools.ParseClientID(req.Id)
	if err != nil {
		return nil, err
	}
	projectID, err := protomap.ParseID("project ID", req.ProjectId)
	if err != nil {
		return nil, err
	}
	s, err := h.todos.CreateSection(
		ctx, userID, id, projectID, req.Name, int(req.Position),
	)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.CreateSectionResponse{Section: protomap.Section(s)}, nil
}

func (h *Handler) UpdateSection(
	ctx context.Context,
	req *todosv1.UpdateSectionRequest,
) (*todosv1.UpdateSectionResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := protomap.ParseID("section ID", req.Id)
	if err != nil {
		return nil, err
	}
	s, err := h.todos.UpdateSection(
		ctx, userID, id, req.Name, int(req.Position),
	)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.UpdateSectionResponse{Section: protomap.Section(s)}, nil
}

func (h *Handler) DeleteSection(
	ctx context.Context,
	req *todosv1.DeleteSectionRequest,
) (*todosv1.DeleteSectionResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := protomap.ParseID("section ID", req.Id)
	if err != nil {
		return nil, err
	}
	if err = h.todos.DeleteSection(ctx, userID, id); err != nil {
		return nil, mapError(err)
	}
	return &todosv1.DeleteSectionResponse{}, nil
}
