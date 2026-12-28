package http

import (
	"context"
	"time"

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

func (h *Handler) todoist(
	ctx context.Context, _ *struct{},
) (*answer[Todoist], error) {
	//nolint:exhaustruct // nothing is known without an account to ask
	out := Todoist{}
	if h.elsewhere.Todoist != nil {
		status, err := h.elsewhere.Todoist.Status(ctx, visitor(ctx))
		if err != nil {
			return nil, h.failed(ctx, err)
		}
		out = Todoist{
			Available:      true,
			Connected:      status.Connected,
			NeedsReconnect: status.NeedsReconnect,
			ConnectedAt:    "",
		}
		if status.Connected {
			out.ConnectedAt = status.ConnectedAt.UTC().Format(time.RFC3339)
		}
	}
	return &answer[Todoist]{Body: out}, nil
}

func (h *Handler) connect(
	ctx context.Context, _ *struct{},
) (*answer[Connect], error) {
	if h.elsewhere.Todoist == nil {
		return nil, h.failed(ctx, services.ErrAppUnavailable)
	}
	url := h.elsewhere.Todoist.AuthorizeURL(visitor(ctx))
	return &answer[Connect]{Body: Connect{URL: url}}, nil
}

func (h *Handler) disconnect(
	ctx context.Context, _ *struct{},
) (*struct{}, error) {
	if h.elsewhere.Todoist == nil {
		return nil, h.failed(ctx, services.ErrAppUnavailable)
	}
	if err := h.elsewhere.Todoist.Disconnect(ctx, visitor(ctx)); err != nil {
		return nil, h.failed(ctx, err)
	}
	return &struct{}{}, nil
}
