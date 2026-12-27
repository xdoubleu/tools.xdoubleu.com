package http

import (
	"context"

	"tools.xdoubleu.com/apps/trains/api/internal/domain"
	"tools.xdoubleu.com/apps/trains/api/internal/services"
)

func (h *Handler) stations(
	ctx context.Context, _ *struct{},
) (*list[Station], error) {
	return h.stationList(ctx)(h.svc.Stations.All(ctx))
}

type typedStation struct {
	Text string `query:"text" required:"true" doc:"A station's id or (part of) its name"`
}

// meantStations answers with one station when the text is clear.
func (h *Handler) meantStations(
	ctx context.Context, in *typedStation,
) (*list[Station], error) {
	return h.stationList(ctx)(h.svc.Stations.Meant(ctx, in.Text))
}

func (h *Handler) stationList(
	ctx context.Context,
) func([]domain.Station, error) (*list[Station], error) {
	return func(found []domain.Station, err error) (*list[Station], error) {
		if err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		return &list[Station]{Body: mapped(found, stationFrom)}, nil
	}
}

type journeySearch struct {
	// The ids of the stations.
	From string `query:"from" required:"true"`
	To   string `query:"to"   required:"true"`
	// Now when left out.
	Time string `query:"time" format:"date-time"`
	// Time is when to arrive, not when to leave.
	ArriveBy bool `query:"arriveBy"`
}

func (h *Handler) searchJourneys(
	ctx context.Context, in *journeySearch,
) (*list[Journey], error) {
	when, err := services.ParseSearchTime(in.Time)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	journeys, err := h.svc.Journey.SearchJourneys(
		ctx, in.From, in.To, when, in.ArriveBy,
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &list[Journey]{Body: mapped(journeys, journeyFrom)}, nil
}

type journeyPath struct {
	ID string `path:"id"`
}

func (h *Handler) journey(
	ctx context.Context, in *journeyPath,
) (*answer[JourneyDetail], error) {
	detail, err := h.svc.JourneyDetail.GetJourneyDetail(ctx, in.ID)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[JourneyDetail]{Body: detailFrom(detail)}, nil
}
