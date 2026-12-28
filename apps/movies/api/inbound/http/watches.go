package http

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
)

// watchBody is when something was watched. Without a day that is unknown.
type watchBody struct {
	Day *Day `json:"day,omitempty" format:"date"`
}

func (b watchBody) day() *time.Time { return (*time.Time)(b.Day) }

// SeasonPath is the address of a season of a series.
type SeasonPath struct {
	TitlePath

	// 0 is the specials.
	Season int `path:"season"`
}

// WatchIndex is the place of a watch in the list of its movie or season.
type WatchIndex struct {
	Index int `path:"index" minimum:"0"`
}

type newWatch struct {
	TitlePath

	Body watchBody
}

func (h *Handler) addWatch(
	ctx context.Context, in *newWatch,
) (*answer[Detail], error) {
	return h.watch(ctx, in.TitlePath, nil, in.Body)
}

type newSeasonWatch struct {
	SeasonPath

	Body watchBody
}

func (h *Handler) addSeasonWatch(
	ctx context.Context, in *newSeasonWatch,
) (*answer[Detail], error) {
	return h.watch(ctx, in.TitlePath, &in.Season, in.Body)
}

func (h *Handler) watch(
	ctx context.Context, in TitlePath, season *int, body watchBody,
) (*answer[Detail], error) {
	return h.change(ctx, in,
		func(owner string, id uuid.UUID) (*domain.Entry, error) {
			return h.movies.AddWatchDate(ctx, owner, id, season, body.day())
		})
}

type changedWatch struct {
	TitlePath
	WatchIndex

	Body watchBody
}

func (h *Handler) editWatch(
	ctx context.Context, in *changedWatch,
) (*answer[Detail], error) {
	return h.redate(ctx, in.TitlePath, nil, in.Index, in.Body)
}

type changedSeasonWatch struct {
	SeasonPath
	WatchIndex

	Body watchBody
}

func (h *Handler) editSeasonWatch(
	ctx context.Context, in *changedSeasonWatch,
) (*answer[Detail], error) {
	return h.redate(ctx, in.TitlePath, &in.Season, in.Index, in.Body)
}

func (h *Handler) redate(
	ctx context.Context, in TitlePath, season *int, index int, body watchBody,
) (*answer[Detail], error) {
	return h.change(ctx, in,
		func(owner string, id uuid.UUID) (*domain.Entry, error) {
			return h.movies.EditWatchDate(ctx, owner, id, season, index, body.day())
		})
}

type watchPath struct {
	TitlePath
	WatchIndex
}

func (h *Handler) removeWatch(
	ctx context.Context, in *watchPath,
) (*answer[Detail], error) {
	return h.unwatch(ctx, in.TitlePath, nil, in.Index)
}

type seasonWatchPath struct {
	SeasonPath
	WatchIndex
}

func (h *Handler) removeSeasonWatch(
	ctx context.Context, in *seasonWatchPath,
) (*answer[Detail], error) {
	return h.unwatch(ctx, in.TitlePath, &in.Season, in.Index)
}

func (h *Handler) unwatch(
	ctx context.Context, in TitlePath, season *int, index int,
) (*answer[Detail], error) {
	return h.change(ctx, in,
		func(owner string, id uuid.UUID) (*domain.Entry, error) {
			return h.movies.RemoveWatchDate(ctx, owner, id, season, index)
		})
}

type seasonChange struct {
	SeasonPath

	Body struct {
		Watched bool `json:"watched"`
	}
}

// setSeasonWatched ticks a season, as watched now, or takes all its watches away.
func (h *Handler) setSeasonWatched(
	ctx context.Context, in *seasonChange,
) (*answer[Detail], error) {
	return h.change(ctx, in.TitlePath,
		func(owner string, id uuid.UUID) (*domain.Entry, error) {
			return h.movies.SetSeasonWatched(
				ctx, owner, id, in.Season, in.Body.Watched, false,
			)
		})
}
