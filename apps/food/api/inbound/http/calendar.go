package http

import (
	"context"

	"github.com/danielgtaylor/huma/v2"

	"tools.xdoubleu.com/apps/food/api/inbound/protomap"
)

// Calendar is how a meal plan shows in calendar apps.
type Calendar struct {
	// Where the calendar is served. Whoever has it can read the plan.
	Path string `json:"path"`
	CalendarSettings
}

// CalendarSettings is what a calendar leaves out.
type CalendarSettings struct {
	HideSlots []string `json:"hideSlots" enum:"breakfast,noon,evening" nullable:"false"`
	HidePast  bool     `json:"hidePast"`
}

type changedCalendar struct {
	Path

	Body CalendarSettings
}

func (h *Handler) calendarRoutes(api huma.API) {
	const calendar = "/food/plans/{id}/calendar"
	huma.Get(api, calendar, h.getCalendar)
	huma.Put(api, calendar, h.changeCalendar, noContent)
	huma.Post(api, calendar+"/new-link", h.newCalendarLink, noContent)
}

func (h *Handler) getCalendar(
	ctx context.Context, in *Path,
) (*answer[Calendar], error) {
	plan, err := h.plans.Get(ctx, in.id(), visitor(ctx))
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[Calendar]{Body: Calendar{
		Path: protomap.ICalURL(plan.ICalToken),
		CalendarSettings: CalendarSettings{
			HideSlots: listOf(plan.ICalHideSlots, func(s string) string { return s }),
			HidePast:  plan.ICalHidePast,
		},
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

func (h *Handler) newCalendarLink(
	ctx context.Context, in *Path,
) (*struct{}, error) {
	_, err := h.plans.RotateICalToken(ctx, in.id(), visitor(ctx))
	return h.done(ctx, err)
}
