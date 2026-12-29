package http

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
)

// CalendarSettings is what a calendar leaves out.
type CalendarSettings struct {
	HideSlots []string `json:"hideSlots" enum:"breakfast,noon,evening" nullable:"false"`
	HidePast  bool     `json:"hidePast"`
}

// CalendarKey is where the visitor goes to Pocket ID to make a calendar key.
type CalendarKey struct {
	URL string `json:"url"`
}

// CalendarLink is the key Pocket ID gave and the plan it is for. It is shown
// once and kept nowhere.
type CalendarLink struct {
	Token string `json:"token"`
	Plan  string `json:"plan"`
}

type changedCalendar struct {
	Path

	Body CalendarSettings
}

type finishCalendarKey struct {
	Body struct {
		State string `json:"state"`
		Code  string `json:"code"`
	}
}

func (h *Handler) calendarRoutes(api huma.API) {
	const calendar = "/food/plans/{id}/calendar"
	huma.Get(api, calendar, h.getCalendar)
	huma.Put(api, calendar, h.changeCalendar, noContent)
	huma.Post(api, calendar+"/key", h.startCalendarKey)
	huma.Post(api, "/food/calendar/key", h.finishCalendarKey)
}

func (h *Handler) getCalendar(
	ctx context.Context, in *Path,
) (*answer[CalendarSettings], error) {
	plan, err := h.plans.Get(ctx, in.id(), visitor(ctx))
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[CalendarSettings]{Body: CalendarSettings{
		HideSlots: listOf(plan.ICalHideSlots, func(s string) string { return s }),
		HidePast:  plan.ICalHidePast,
	}}, nil
}

func (h *Handler) changeCalendar(
	ctx context.Context, in *changedCalendar,
) (*struct{}, error) {
	// The rest of the plan, such as its name, stays as it is.
	plan, err := h.plans.Get(ctx, in.id(), visitor(ctx))
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	plan.ICalHideSlots, plan.ICalHidePast = in.Body.HideSlots, in.Body.HidePast
	return h.done(ctx, h.plans.Update(ctx, visitor(ctx), *plan))
}

func (h *Handler) startCalendarKey(
	ctx context.Context, in *Path,
) (*answer[CalendarKey], error) {
	url, err := h.calendar.Start(ctx, in.id(), visitor(ctx))
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[CalendarKey]{Body: CalendarKey{URL: url}}, nil
}

func (h *Handler) finishCalendarKey(
	ctx context.Context, in *finishCalendarKey,
) (*answer[CalendarLink], error) {
	key, err := h.calendar.Finish(
		ctx, in.Body.State, in.Body.Code, visitor(ctx),
	)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[CalendarLink]{Body: CalendarLink{
		Token: key.Token, Plan: key.PlanID.String(),
	}}, nil
}
