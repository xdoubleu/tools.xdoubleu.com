package http

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
)

type titlesQuery struct {
	ListQuery

	Status string `query:"status" enum:"want,watching,watched,dropped"`
	Type   string `query:"type"   enum:"movie,series"`
	Sort   string `query:"sort"   enum:"added,title,release,rating"    default:"added"`
	// Only titles with this in their name.
	Search string `query:"search" maxLength:"200"`
	// Only watched series with a season that came out since.
	NewSeason bool `query:"newSeason"`
	// Only what streams on the visitor's own services.
	OnMyServices bool  `query:"onMyServices"`
	Limit        int32 `query:"limit"        minimum:"1" maximum:"200" default:"50"`
	Offset       int32 `query:"offset"       minimum:"0"`
}

func (h *Handler) list(
	ctx context.Context, in *titlesQuery,
) (*answer[Titles], error) {
	owner, err := h.owner(ctx, in.ListQuery)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	entries, more, err := h.movies.List(ctx, owner, domain.ListFilter{
		Status:       in.Status,
		MediaType:    in.Type,
		Sort:         in.Sort,
		Search:       in.Search,
		NewSeason:    in.NewSeason,
		OnMyServices: in.OnMyServices,
		Limit:        in.Limit,
		Offset:       in.Offset,
	})
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[Titles]{Body: Titles{
		Titles: listOf(entries, titleFrom), More: more,
	}}, nil
}

type newTitle struct {
	ListQuery

	Body struct {
		Type   string `json:"type"   enum:"movie,series"`
		TMDBID int64  `json:"tmdbId"`
		Status string `json:"status" enum:"want,watched"`
		// Watched, but not known when. Without this it was now.
		UnknownDate bool `json:"unknownDate,omitempty"`
	}
}

func (h *Handler) add(ctx context.Context, in *newTitle) (*answer[Detail], error) {
	owner, err := h.owner(ctx, in.ListQuery)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	entry, err := h.movies.Add(
		ctx, owner, in.Body.Type, in.Body.TMDBID, in.Body.Status, in.Body.UnknownDate,
	)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[Detail]{Body: detailFrom(entry)}, nil
}

func (h *Handler) get(ctx context.Context, in *TitlePath) (*answer[Detail], error) {
	return h.change(ctx, *in,
		func(owner string, id uuid.UUID) (*domain.Entry, error) {
			return h.movies.Get(ctx, owner, id)
		})
}

func (h *Handler) remove(ctx context.Context, in *TitlePath) (*struct{}, error) {
	owner, err := h.owner(ctx, in.ListQuery)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	if err = h.movies.Remove(ctx, owner, idOf(in.ID)); err != nil {
		return nil, h.failed(ctx, err)
	}
	return nil, nil //nolint:nilnil // no content
}

type statusChange struct {
	TitlePath

	Body struct {
		Status string `json:"status" enum:"want,watching,watched,dropped"`
		// Watched, but not known when. Without this it was now.
		UnknownDate bool `json:"unknownDate,omitempty"`
	}
}

func (h *Handler) setStatus(
	ctx context.Context, in *statusChange,
) (*answer[Detail], error) {
	return h.change(ctx, in.TitlePath,
		func(owner string, id uuid.UUID) (*domain.Entry, error) {
			return h.movies.SetStatus(
				ctx, owner, id, in.Body.Status, in.Body.UnknownDate,
			)
		})
}

type ratingChange struct {
	TitlePath

	Body struct {
		Rating int `json:"rating" minimum:"1" maximum:"5"`
	}
}

func (h *Handler) setRating(
	ctx context.Context, in *ratingChange,
) (*answer[Detail], error) {
	return h.rate(ctx, in.TitlePath, &in.Body.Rating)
}

func (h *Handler) clearRating(
	ctx context.Context, in *TitlePath,
) (*answer[Detail], error) {
	return h.rate(ctx, *in, nil)
}

func (h *Handler) rate(
	ctx context.Context, in TitlePath, rating *int,
) (*answer[Detail], error) {
	return h.change(ctx, in,
		func(owner string, id uuid.UUID) (*domain.Entry, error) {
			return h.movies.SetRating(ctx, owner, id, rating)
		})
}
