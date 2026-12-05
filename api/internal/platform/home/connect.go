package home

import (
	"context"

	"connectrpc.com/connect/v2"

	homev1 "tools.xdoubleu.com/gen/home/v1"
	"tools.xdoubleu.com/gen/home/v1/homev1connect"
	"tools.xdoubleu.com/internal/kit/constants"
	"tools.xdoubleu.com/internal/kit/contexttools"
	sharedmodels "tools.xdoubleu.com/internal/models"
)

// Handler serves home.v1.HomeService.
type Handler struct {
	today *Service
}

var _ homev1connect.HomeServiceHandler = (*Handler)(nil)

// NewHandler returns a Handler backed by the home summary service.
func NewHandler(today *Service) *Handler {
	return &Handler{today: today}
}

func (h *Handler) GetToday(
	ctx context.Context,
	_ *homev1.GetTodayRequest,
) (*homev1.GetTodayResponse, error) {
	user := contexttools.GetValue[sharedmodels.User](ctx, constants.UserContextKey)
	if user == nil {
		return nil, connect.NewError(
			connect.CodeUnauthenticated, "user not authenticated",
		)
	}
	return Proto(h.today.Get(ctx, user)), nil
}
