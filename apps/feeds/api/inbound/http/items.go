package http

import (
	"context"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/apps/feeds/api/internal/services"
)

type page struct {
	Limit  int32 `query:"limit"  minimum:"1" maximum:"100" default:"20"`
	Offset int32 `query:"offset" minimum:"0"`
}

// stream lists what is worth reading first, from what the visitor opened, read and
// dismissed before.
func (h *Handler) stream(ctx context.Context, in *page) (*answer[Stream], error) {
	items, more, err := h.feeds.ListCuratedPage(
		ctx, visitor(ctx), int(in.Limit), int(in.Offset),
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[Stream]{Body: Stream{
		Items: listOf(items, streamItemFrom), More: more,
	}}, nil
}

type itemsQuery struct {
	page

	View string `query:"view" enum:"saved,expired,filtered" default:"saved"`
	// Only what came in through this feed.
	Feed string `query:"feed"`
}

func (h *Handler) items(ctx context.Context, in *itemsQuery) (*answer[Items], error) {
	view := map[string]services.ListView{
		"saved":    services.ViewInbox,
		"expired":  services.ViewExpired,
		"filtered": services.ViewFiltered,
	}[in.View]
	items, more, err := h.feeds.ListItems(
		ctx, visitor(ctx), in.Limit, in.Offset, false, feedOf(in.Feed), true, view,
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[Items]{Body: Items{
		Items: listOf(items, itemFrom), More: more,
	}}, nil
}

func (h *Handler) article(ctx context.Context, in *Path) (*answer[Article], error) {
	item, err := h.feeds.GetItem(ctx, visitor(ctx), idOf(in.ID))
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[Article]{Body: Article{
		Item: itemFrom(*item), ContentHTML: item.ContentHTML,
	}}, nil
}

func (h *Handler) signal(
	ctx context.Context, in *Path, kind string,
) (*struct{}, error) {
	return h.done(ctx,
		h.feeds.RecordItemSignal(ctx, visitor(ctx), idOf(in.ID), kind))
}

// opened remembers that an item was opened, which ranks the ones like it higher.
func (h *Handler) opened(ctx context.Context, in *Path) (*struct{}, error) {
	return h.signal(ctx, in, domain.SignalOpened)
}

func (h *Handler) dismiss(ctx context.Context, in *Path) (*struct{}, error) {
	return h.signal(ctx, in, domain.SignalDismissed)
}

func (h *Handler) undismiss(ctx context.Context, in *Path) (*struct{}, error) {
	return h.done(ctx, h.feeds.UndismissItem(ctx, visitor(ctx), idOf(in.ID)))
}

type readItem struct {
	Path

	Body struct {
		// How far the visitor got, in percent. It never goes down.
		Progress *int32 `json:"progress,omitempty" minimum:"0" maximum:"100"`
	}
}

func (h *Handler) read(ctx context.Context, in *readItem) (*struct{}, error) {
	return h.update(ctx, in.ID, new(true), nil, in.Body.Progress)
}

func (h *Handler) unread(ctx context.Context, in *Path) (*struct{}, error) {
	return h.update(ctx, in.ID, new(false), nil, nil)
}

func (h *Handler) bookmark(ctx context.Context, in *Path) (*struct{}, error) {
	return h.update(ctx, in.ID, nil, new(true), nil)
}

func (h *Handler) unbookmark(ctx context.Context, in *Path) (*struct{}, error) {
	return h.update(ctx, in.ID, nil, new(false), nil)
}

func (h *Handler) update(
	ctx context.Context, id string, read, bookmarked *bool, progress *int32,
) (*struct{}, error) {
	_, err := h.feeds.UpdateItem(
		ctx, visitor(ctx), idOf(id), read, bookmarked, progress,
	)
	return h.done(ctx, err)
}

// restore puts an expired or filtered item back in the stream, for good.
func (h *Handler) restore(ctx context.Context, in *Path) (*struct{}, error) {
	_, err := h.feeds.RestoreItem(ctx, visitor(ctx), idOf(in.ID))
	return h.done(ctx, err)
}
