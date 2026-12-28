// Package http serves the API of Games.
package http

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"tools.xdoubleu.com/apps/games/api/internal/services"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/rest"
)

// Handler serves someone's own Steam library.
type Handler struct {
	services  *services.Services
	refresher *services.Refresher
	errors    rest.Errors
}

// New returns the handler on the services. Refreshes run through starter.
func New(
	s *services.Services, starter services.Starter, logger *slog.Logger,
) *Handler {
	return &Handler{
		services:  s,
		refresher: services.NewRefresher(logger, starter, s.Steam.SyncUser),
		errors: rest.NewErrors(logger,
			// A range is an address, so an unknown one is not found.
			rest.Status{Err: services.ErrInvalidBucket, Status: http.StatusNotFound},
			rest.Status{Err: services.ErrNoSteamData, Status: http.StatusBadGateway},
		),
	}
}

// Owned adds the routes, which all act on the visitor's own library.
func (h *Handler) Owned(api huma.API) {
	huma.Get(api, "/games/library", h.library)
	huma.Get(api, "/games/library/{id}", h.game)
	huma.Put(api, "/games/library/{id}/favourite", h.setFavourite)
	huma.Put(api, "/games/library/{id}/co-op", h.setCoOp)
	huma.Post(api, "/games/library/{id}/refresh", h.refreshGame)
	huma.Get(api, "/games/refresh", h.refreshState)
	huma.Post(api, "/games/refresh", h.refresh, accepted)
	huma.Get(api, "/games/recent", h.recent)
	huma.Get(api, "/games/wishlist", h.wishlist)
	huma.Get(api, "/games/series", h.series)
	huma.Get(api, "/games/distribution/{bucket}", h.distribution)
	huma.Get(api, "/games/progress", h.progress)
	huma.Get(api, "/games/settings", h.settings)
	huma.Put(api, "/games/settings", h.saveSettings, noContent)
}

type answer[T any] struct{ Body T }

type answers[T any] struct {
	Body []T `nullable:"false"`
}

func accepted(op *huma.Operation)  { op.DefaultStatus = http.StatusAccepted }
func noContent(op *huma.Operation) { op.DefaultStatus = http.StatusNoContent }

// owner is who sent the request; the gate lets nobody through without.
func owner(ctx context.Context) string {
	return contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey).ID
}

// one answers with a single thing, or with what went wrong.
func one[In, Out any](
	ctx context.Context, h *Handler, convert func(In) Out,
) func(In, error) (*answer[Out], error) {
	return func(got In, err error) (*answer[Out], error) {
		if err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		return &answer[Out]{Body: convert(got)}, nil
	}
}

// many answers with a list, or with what went wrong.
func many[In, Out any](
	ctx context.Context, h *Handler, convert func(In) Out,
) func([]In, error) (*answers[Out], error) {
	return func(got []In, err error) (*answers[Out], error) {
		if err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		return &answers[Out]{Body: listOf(got, convert)}, nil
	}
}
