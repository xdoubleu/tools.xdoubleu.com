package http

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

// ForApps adds what other apps that need Feeds may ask on someone's behalf.
func (h *Handler) ForApps(api huma.API) {
	huma.Get(api, "/feeds/people/{userId}/items/search", h.appSearchItems)
	huma.Get(api, "/feeds/people/{userId}/items/{itemId}", h.appItem)
}

type appItemPath struct {
	UserID string `path:"userId"`
	ItemID string `path:"itemId" format:"uuid"`
}

type appSearchQuery struct {
	UserID string `path:"userId"`
	Query  string `              query:"query" maxLength:"200"`
}

type appItem struct {
	Title      string `json:"title"`
	SourceURL  string `json:"sourceUrl"`
	Read       bool   `json:"read"`
	Bookmarked bool   `json:"bookmarked"`
}

type appChoice struct {
	ID    uuid.UUID `json:"id"    format:"uuid"`
	Title string    `json:"title"`
}

func (h *Handler) appItem(
	ctx context.Context, in *appItemPath,
) (*answer[appItem], error) {
	id, err := uuid.Parse(in.ItemID)
	if err != nil {
		id = uuid.Nil
	}
	item, err := h.feeds.GetItem(ctx, in.UserID, id)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[appItem]{Body: appItem{
		Title:      item.Title,
		SourceURL:  item.SourceURL,
		Read:       item.ReadAt != nil,
		Bookmarked: item.Bookmarked,
	}}, nil
}

func (h *Handler) appSearchItems(
	ctx context.Context, in *appSearchQuery,
) (*answers[appChoice], error) {
	const searchLimit = 20
	found, err := h.feeds.SearchItems(ctx, in.UserID, in.Query, searchLimit)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	out := make([]appChoice, 0, len(found))
	for _, item := range found {
		out = append(out, appChoice{ID: item.ID, Title: item.Title})
	}
	return &answers[appChoice]{Body: out}, nil
}
