package connect

import (
	"context"

	"tools.xdoubleu.com/apps/taste/internal/protomap"
	tastev1 "tools.xdoubleu.com/gen/taste/v1"
)

func (h *Handler) ListBacklogVerdicts(
	ctx context.Context,
	req *tastev1.ListBacklogVerdictsRequest,
) (*tastev1.ListBacklogVerdictsResponse, error) {
	sc, err := h.scopeOf(ctx, req.Shared)
	if err != nil {
		return nil, err
	}
	vs, err := h.svc.Triage.Verdicts(ctx, sc, req.App)
	if err != nil {
		return nil, mapError(err)
	}
	return protomap.BacklogVerdicts(vs), nil
}

func (h *Handler) KeepBacklogItem(
	ctx context.Context,
	req *tastev1.KeepBacklogItemRequest,
) (*tastev1.KeepBacklogItemResponse, error) {
	sc, err := h.scopeOf(ctx, req.Shared)
	if err != nil {
		return nil, err
	}
	if err = h.svc.Triage.KeepItem(ctx, sc, req.App, req.ItemId); err != nil {
		return nil, mapError(err)
	}
	return &tastev1.KeepBacklogItemResponse{}, nil
}
