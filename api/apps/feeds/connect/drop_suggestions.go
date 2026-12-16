package connect

import (
	"context"

	"tools.xdoubleu.com/apps/feeds/internal/protomap"
	feedsv1 "tools.xdoubleu.com/gen/feeds/v1"
)

func (h *Handler) GetDropSuggestions(
	ctx context.Context,
	_ *feedsv1.GetDropSuggestionsRequest,
) (*feedsv1.GetDropSuggestionsResponse, error) {
	user, cerr := feedUser(ctx)
	if cerr != nil {
		return nil, cerr
	}

	suggestions, err := h.feeds.GetDropSuggestions(ctx, user.ID)
	if err != nil {
		return nil, mapError(err)
	}

	out := make([]*feedsv1.DropSuggestion, len(suggestions))
	for i, s := range suggestions {
		out[i] = protomap.DropSuggestion(s)
	}
	return &feedsv1.GetDropSuggestionsResponse{Suggestions: out}, nil
}

func (h *Handler) DismissDropSuggestion(
	ctx context.Context,
	req *feedsv1.DismissDropSuggestionRequest,
) (*feedsv1.DismissDropSuggestionResponse, error) {
	user, cerr := feedUser(ctx)
	if cerr != nil {
		return nil, cerr
	}
	feedID, cerr := parseFeedID(req.FeedId)
	if cerr != nil {
		return nil, cerr
	}

	if err := h.feeds.DismissDropSuggestion(ctx, user.ID, feedID); err != nil {
		return nil, mapError(err)
	}
	return &feedsv1.DismissDropSuggestionResponse{}, nil
}
