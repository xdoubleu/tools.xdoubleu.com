package http

import (
	"context"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/services"
)

func (h *Handler) links(context.Context, *struct{}) (*answer[Links], error) {
	return &answer[Links]{Body: Links{
		Books: h.elsewhere.Books != nil, Feeds: h.elsewhere.Feeds != nil,
	}}, nil
}

type searchQuery struct {
	Query string `query:"query" maxLength:"200"`
}

type search func(
	ctx context.Context, userID, query string,
) ([]domain.LinkChoice, error)

func (h *Handler) find(
	ctx context.Context, in *searchQuery, look search,
) (*answers[Choice], error) {
	found, err := look(ctx, visitor(ctx), in.Query)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answers[Choice]{Body: choicesFrom(found)}, nil
}

func (h *Handler) books(
	ctx context.Context, in *searchQuery,
) (*answers[Choice], error) {
	if h.elsewhere.Books == nil {
		return nil, h.failed(ctx, services.ErrAppUnavailable)
	}
	return h.find(ctx, in, h.elsewhere.Books.SearchBooks)
}

func (h *Handler) feedItems(
	ctx context.Context, in *searchQuery,
) (*answers[Choice], error) {
	if h.elsewhere.Feeds == nil {
		return nil, h.failed(ctx, services.ErrAppUnavailable)
	}
	return h.find(ctx, in, h.elsewhere.Feeds.SearchFeedItems)
}
