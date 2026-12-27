// Package http serves the API of Trains.
package http

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"tools.xdoubleu.com/apps/trains/api/internal/services"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/rest"
)

// Handler serves stations, journeys and the visitor's saved commutes.
type Handler struct {
	svc    *services.Services
	errors rest.Errors
}

// New returns the handler on the services' rules.
func New(svc *services.Services, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, errors: rest.NewErrors(
		logger,
		rest.Status{Err: services.ErrUnknownStation, Status: http.StatusNotFound},
		rest.Status{
			Err: services.ErrRateLimited, Status: http.StatusServiceUnavailable,
		},
		rest.Status{
			Err: services.ErrInvalidCommute, Status: http.StatusUnprocessableEntity,
		},
		rest.Status{
			Err: services.ErrInvalidJourneyID, Status: http.StatusUnprocessableEntity,
		},
		rest.Status{
			Err: services.ErrInvalidTime, Status: http.StatusUnprocessableEntity,
		},
	)}
}

// Register adds the routes.
func (h *Handler) Register(api huma.API) {
	huma.Get(api, "/trains/stations", h.stations)
	huma.Get(api, "/trains/stations/meant", h.meantStations)
	huma.Get(api, "/trains/journeys", h.searchJourneys)
	huma.Get(api, "/trains/journeys/{id}", h.journey)
	huma.Get(api, "/trains/commutes", h.listCommutes)
	huma.Post(api, "/trains/commutes", h.createCommute, status(http.StatusCreated))
	huma.Put(api, "/trains/commutes/{id}", h.updateCommute)
	huma.Delete(
		api, "/trains/commutes/{id}", h.deleteCommute, status(http.StatusNoContent),
	)
}

func status(code int) func(*huma.Operation) {
	return func(op *huma.Operation) { op.DefaultStatus = code }
}

type answer[T any] struct{ Body T }

type list[T any] struct {
	Body []T `nullable:"false"`
}

// user is who sent the request; the gate lets nobody through without.
func user(ctx context.Context) string {
	return contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey).ID
}
