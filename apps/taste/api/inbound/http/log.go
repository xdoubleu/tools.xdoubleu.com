package http

import (
	"context"

	"tools.xdoubleu.com/platform/api/consumption"
)

func (h *Handler) stats(ctx context.Context, in *ListQuery) (*answer[Stats], error) {
	sc, err := h.scope(ctx, *in)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	stats, rates, err := h.svc.Reads.Stats(ctx, sc)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[Stats]{Body: Stats{
		Domains:     each(stats.Domains, domainFrom),
		Months:      each(stats.Months, monthFrom),
		TopTags:     each(stats.TopTags, rankedFrom),
		TopCreators: each(stats.TopCreators, rankedFrom),
		HitRates:    each(rates, hitRateFrom),
	}}, nil
}

type eventsQuery struct {
	ListQuery

	Domain string `query:"domain" enum:"books,feeds,games,movies,series,podcasts"`

	Limit  int32 `query:"limit"  minimum:"1" maximum:"100" default:"50"`
	Offset int32 `query:"offset" minimum:"0"`
}

func (h *Handler) events(
	ctx context.Context,
	in *eventsQuery,
) (*answer[Events], error) {
	sc, err := h.scope(ctx, in.ListQuery)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	page, more, err := h.svc.Reads.Events(
		ctx, sc, consumption.Domain(in.Domain), in.Limit, in.Offset,
	)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[Events]{
		Body: Events{Events: each(page, eventFrom), More: more},
	}, nil
}
