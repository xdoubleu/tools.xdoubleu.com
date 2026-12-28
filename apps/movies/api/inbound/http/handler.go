// Package http serves the API of Movies.
package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
	"tools.xdoubleu.com/apps/movies/api/internal/services"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	"tools.xdoubleu.com/platform/api/app"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/rest"
)

// Handler serves someone's own list of movies and series, and their family's.
type Handler struct {
	movies *services.MovieService
	errors rest.Errors
}

// New returns the handler on the service's rules.
func New(movies *services.MovieService, logger *slog.Logger) *Handler {
	return &Handler{movies: movies, errors: rest.NewErrors(logger, rest.Status{
		Err: services.ErrNotConfigured, Status: http.StatusServiceUnavailable,
	})}
}

// Owned adds the routes, which all act on a list the visitor may use.
func (h *Handler) Owned(api huma.API) {
	huma.Get(api, "/movies/titles", h.list)
	huma.Post(api, "/movies/titles", h.add, created)
	huma.Get(api, "/movies/titles/{id}", h.get)
	huma.Delete(api, "/movies/titles/{id}", h.remove, noContent)
	huma.Put(api, "/movies/titles/{id}/status", h.setStatus)
	huma.Put(api, "/movies/titles/{id}/rating", h.setRating)
	huma.Delete(api, "/movies/titles/{id}/rating", h.clearRating)

	huma.Post(api, "/movies/titles/{id}/watches", h.addWatch, created)
	huma.Put(api, "/movies/titles/{id}/watches/{index}", h.editWatch)
	huma.Delete(api, "/movies/titles/{id}/watches/{index}", h.removeWatch)

	const season = "/movies/titles/{id}/seasons/{season}"
	huma.Put(api, season+"/watched", h.setSeasonWatched)
	huma.Post(api, season+"/watches", h.addSeasonWatch, created)
	huma.Put(api, season+"/watches/{index}", h.editSeasonWatch)
	huma.Delete(api, season+"/watches/{index}", h.removeSeasonWatch)

	huma.Get(api, "/movies/search", h.search)
	huma.Get(api, "/movies/stats", h.stats)
	huma.Get(api, "/movies/services", h.services)
	huma.Put(api, "/movies/services/{id}", h.addService, noContent)
	huma.Delete(api, "/movies/services/{id}", h.removeService, noContent)
}

type answer[T any] struct{ Body T }

type answers[T any] struct {
	Body []T `nullable:"false"`
}

func created(op *huma.Operation)   { op.DefaultStatus = http.StatusCreated }
func noContent(op *huma.Operation) { op.DefaultStatus = http.StatusNoContent }

// visitor is who sent the request; the gate lets nobody through without.
func visitor(ctx context.Context) string {
	return contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey).ID
}

// ListQuery says whose list a request is about.
type ListQuery struct {
	List string `query:"list" enum:"mine,family" default:"mine"`
}

// owner is whose list the request is about: the visitor's, or their family's.
func (h *Handler) owner(ctx context.Context, q ListQuery) (string, error) {
	return h.movies.Owner(ctx, visitor(ctx), q.List == "family")
}

// failed answers with what went wrong.
func (h *Handler) failed(ctx context.Context, err error) error {
	var own *app.HTTPError
	if errors.As(err, &own) {
		return huma.NewError(http.StatusUnprocessableEntity, own.Message)
	}
	return h.errors.Answer(ctx, err)
}

// TitlePath is the address of a title on a list.
type TitlePath struct {
	ListQuery

	ID string `path:"id"`
}

// idOf reads an ID from an address. One that is none finds nothing, like any
// other unknown ID.
func idOf(raw string) uuid.UUID {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil
	}
	return id
}

// change does something to a title on a list, and answers with the title after.
func (h *Handler) change(
	ctx context.Context,
	in TitlePath,
	do func(owner string, id uuid.UUID) (*domain.Entry, error),
) (*answer[Detail], error) {
	owner, err := h.owner(ctx, in.ListQuery)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	entry, err := do(owner, idOf(in.ID))
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[Detail]{Body: detailFrom(entry)}, nil
}
