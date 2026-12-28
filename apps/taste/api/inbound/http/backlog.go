package http

import "context"

func (h *Handler) backlog(
	ctx context.Context,
	in *ListQuery,
) (*answers[Verdict], error) {
	sc, err := h.scope(ctx, *in)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	verdicts, err := h.svc.Triage.Verdicts(ctx, sc, "")
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answers[Verdict]{Body: each(verdicts, verdictFrom)}, nil
}

type itemPath struct {
	ListQuery

	App string `path:"app"`
	ID  string `path:"id"`
}

// keep takes something off the list of what to drop. Its own app isn't told.
func (h *Handler) keep(ctx context.Context, in *itemPath) (*struct{}, error) {
	sc, err := h.scope(ctx, in.ListQuery)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	if err = h.svc.Triage.KeepItem(ctx, sc, in.App, in.ID); err != nil {
		return nil, h.failed(ctx, err)
	}
	return nil, nil //nolint:nilnil // there is nothing to answer
}
