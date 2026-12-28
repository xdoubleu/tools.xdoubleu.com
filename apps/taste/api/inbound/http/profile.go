package http

import (
	"context"

	"tools.xdoubleu.com/apps/taste/api/internal/services"
)

func (h *Handler) profile(
	ctx context.Context,
	in *ListQuery,
) (*answer[Profile], error) {
	sc, err := h.scope(ctx, *in)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	//nolint:exhaustruct // filled in once there is a profile
	out := Profile{Run: Run{Configured: h.svc.Profiles.Configured()}}
	p, err := h.svc.Profiles.Get(ctx, sc.Subject)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	if p != nil {
		out.Sections, out.Model = sectionsFrom(p.Sections), p.Model
		out.Run = Run{
			Configured:  out.Configured,
			GeneratedAt: p.GeneratedAt, Pending: p.Pending, LastError: p.LastError,
			NextRefreshAt: services.NextRefreshAt(p.RequestedAt),
		}
	}
	return &answer[Profile]{Body: out}, nil
}

func (h *Handler) refreshProfile(
	ctx context.Context,
	in *ListQuery,
) (*struct{}, error) {
	sc, err := h.scope(ctx, *in)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	accepted, err := h.svc.Profiles.Request(ctx, sc.Subject)
	return nil, h.refreshed(ctx, accepted, err)
}
