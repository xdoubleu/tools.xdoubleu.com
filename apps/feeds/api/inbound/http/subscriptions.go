package http

import (
	"context"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/apps/feeds/api/internal/services"
)

func (h *Handler) subscriptions(
	ctx context.Context, _ *struct{},
) (*answers[Subscription], error) {
	return many(ctx, h, subscriptionFrom)(h.feeds.List(ctx, visitor(ctx)))
}

func (h *Handler) stats(ctx context.Context, _ *struct{}) (*answers[Stats], error) {
	stats, _, err := h.feeds.GetStats(ctx, visitor(ctx))
	return many(ctx, h, statsFrom)(stats, err)
}

type newSubscription struct {
	Body struct {
		// A site is a page without a feed, whose links to posts are looked for.
		Kind string `json:"kind"            enum:"rss,email,site"`
		URL  string `json:"url,omitempty"                         maxLength:"2000"`
		// Without this the feed's own.
		Title string `json:"title,omitempty" maxLength:"500"`
	}
}

func (h *Handler) subscribe(
	ctx context.Context, in *newSubscription,
) (*answer[NewSubscription], error) {
	kind := in.Body.Kind
	if kind == "site" {
		kind = domain.FeedSourceScrape
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	feed, address, err := h.feeds.CreateFeed(ctx, visitor(ctx), services.NewFeed{
		Kind: kind, URL: in.Body.URL, Title: in.Body.Title,
	})
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[NewSubscription]{Body: NewSubscription{
		Subscription: subscriptionFrom(*feed), Address: address,
	}}, nil
}

type changedSubscription struct {
	Path

	Body struct {
		Title string `json:"title" maxLength:"500"`
		// 0 means never. Left out, it stays the same.
		ExpiryDays *int `json:"expiryDays,omitempty" minimum:"0" maximum:"3650"`
	}
}

func (h *Handler) change(
	ctx context.Context, in *changedSubscription,
) (*struct{}, error) {
	return h.done(ctx, h.feeds.Update(
		ctx, visitor(ctx), idOf(in.ID), in.Body.Title, in.Body.ExpiryDays,
	))
}

// unsubscribe removes a feed, with everything that came in through it.
func (h *Handler) unsubscribe(ctx context.Context, in *Path) (*struct{}, error) {
	return h.done(ctx, h.feeds.Delete(ctx, visitor(ctx), idOf(in.ID)))
}

// refresh starts looking for new items. What goes wrong shows up at the feed.
func (h *Handler) refresh(ctx context.Context, in *Path) (*struct{}, error) {
	return h.done(ctx, h.feeds.StartRefresh(ctx, visitor(ctx), idOf(in.ID)))
}

// unhealthy lists everyone's feeds that fail, for an admin.
func (h *Handler) unhealthy(
	ctx context.Context, _ *struct{},
) (*answers[UnhealthyFeed], error) {
	return many(ctx, h, unhealthyFrom)(h.feeds.ListUnhealthyAs(ctx, user(ctx)))
}
