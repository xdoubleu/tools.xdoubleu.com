package http

import (
	"context"
	"time"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
)

// ModeQuery narrows a library to one play mode.
type ModeQuery struct {
	Mode string `query:"mode" enum:"all,solo,co-op" default:"all"`
}

func (q ModeQuery) mode() (domain.PlayMode, error) {
	return domain.ParsePlayMode(q.Mode)
}

func (h *Handler) library(
	ctx context.Context, in *ModeQuery,
) (*answer[Library], error) {
	mode, err := in.mode()
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	// The history has an address of its own; here a day of it is enough.
	now := time.Now()
	return one(ctx, h, libraryFrom)(
		h.services.Library.GetSteam(ctx, owner(ctx), now, now, mode),
	)
}

func (h *Handler) recent(
	ctx context.Context, _ *struct{},
) (*answers[RecentGame], error) {
	return many(ctx, h, recentFrom)(
		h.services.Steam.GetRecentlyActive(ctx, owner(ctx)),
	)
}

func (h *Handler) wishlist(
	ctx context.Context, _ *struct{},
) (*answers[WishlistGame], error) {
	return many(ctx, h, wishlistFrom)(h.services.Steam.GetWishlist(ctx, owner(ctx)))
}

func (h *Handler) series(
	ctx context.Context, _ *struct{},
) (*answers[Series], error) {
	return many(ctx, h, seriesFrom)(h.services.Series.GetSeries(ctx, owner(ctx)))
}

type bucketPath struct {
	ModeQuery

	// 0 is 0 to 9% complete, 10 is 100%.
	Bucket int `path:"bucket"`
}

func (h *Handler) distribution(
	ctx context.Context, in *bucketPath,
) (*answer[Range], error) {
	mode, err := in.mode()
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	label, games, err := h.services.Progress.GetDistributionBucket(
		ctx, owner(ctx), in.Bucket, mode,
	)
	return one(ctx, h, func(games []domain.Game) Range {
		return Range{Label: label, Games: listOf(games, gameFrom)}
	})(games, err)
}

type periodQuery struct {
	From Day `query:"from" format:"date" required:"true"`
	To   Day `query:"to"   format:"date" required:"true"`
}

func (h *Handler) progress(
	ctx context.Context, in *periodQuery,
) (*answers[Rate], error) {
	days, rates, err := h.services.Progress.GetByDates(
		ctx, owner(ctx), time.Time(in.From), time.Time(in.To),
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	body := make([]Rate, len(days))
	for i, day := range days {
		body[i] = Rate{Day: day, Rate: percent(rates[i])}
	}
	return &answers[Rate]{Body: body}, nil
}

func (h *Handler) refresh(
	ctx context.Context, _ *struct{},
) (*answer[RefreshState], error) {
	h.refresher.Start(ctx, owner(ctx))
	return h.refreshState(ctx, nil)
}

func (h *Handler) refreshState(
	ctx context.Context, _ *struct{},
) (*answer[RefreshState], error) {
	state := h.refresher.State(owner(ctx))
	return one(ctx, h, func(last *time.Time) RefreshState {
		return RefreshState{
			Running: state.Running, Failed: state.Failed,
			Processed: state.Processed, Total: state.Total,
			LastSyncedAt: last,
		}
	})(h.services.Steam.GetLastSyncedAt(ctx, owner(ctx)))
}
