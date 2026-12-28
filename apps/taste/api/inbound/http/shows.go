package http

import "context"

func (h *Handler) shows(ctx context.Context, _ *struct{}) (*answers[Show], error) {
	shows, err := h.svc.Shows.List(ctx, visitor(ctx))
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answers[Show]{Body: each(shows, showFrom)}, nil
}

type showInput struct {
	Body struct {
		ITunesID int64 `json:"itunesId" minimum:"1"`
	}
}

func (h *Handler) addShow(ctx context.Context, in *showInput) (*answer[Show], error) {
	show, err := h.svc.Shows.Add(ctx, visitor(ctx), in.Body.ITunesID)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[Show]{Body: showFrom(*show)}, nil
}

type showPath struct {
	ID string `path:"id"`
}

func (h *Handler) removeShow(ctx context.Context, in *showPath) (*struct{}, error) {
	if err := h.svc.Shows.Remove(ctx, visitor(ctx), idOf(in.ID)); err != nil {
		return nil, h.failed(ctx, err)
	}
	return nil, nil //nolint:nilnil // there is nothing to answer
}

type searchQuery struct {
	Query string `query:"query" required:"true" minLength:"2" maxLength:"200"`
}

func (h *Handler) searchShows(
	ctx context.Context,
	in *searchQuery,
) (*answers[Found], error) {
	found, err := h.svc.Shows.Search(ctx, visitor(ctx), in.Query)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answers[Found]{Body: each(found, foundFrom)}, nil
}
