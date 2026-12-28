// Package http serves the API of Learning paths.
package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/services"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	"tools.xdoubleu.com/platform/api/app"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/rest"
)

// Elsewhere is what the API asks outside the app; a nil one can't be reached.
type Elsewhere struct {
	Books   services.BookSearch
	Feeds   services.FeedSearch
	Todoist services.TodoistAccount
}

// Handler serves someone's own learning paths.
type Handler struct {
	paths     *services.LearningPathService
	elsewhere Elsewhere
	errors    rest.Errors
}

// New returns the handler on the service's rules.
func New(
	paths *services.LearningPathService,
	elsewhere Elsewhere,
	logger *slog.Logger,
) *Handler {
	return &Handler{
		paths:     paths,
		elsewhere: elsewhere,
		errors: rest.NewErrors(logger, rest.Status{
			Err: services.ErrAppUnavailable, Status: http.StatusServiceUnavailable,
		}),
	}
}

// Owned adds the routes, which all act on the visitor's own paths.
func (h *Handler) Owned(api huma.API) {
	const path = "/learningpaths/paths/{id}"
	huma.Get(api, "/learningpaths/paths", h.list)
	huma.Post(api, "/learningpaths/paths", h.create, created)
	huma.Get(api, path, h.get)
	huma.Put(api, path, h.update, noContent)
	huma.Delete(api, path, h.remove, noContent)
	huma.Put(api, path+"/paused", h.setPaused, noContent)
	huma.Post(api, path+"/modules/{moduleId}/quiz", h.answerQuiz)
	huma.Put(api, "/learningpaths/items/{id}/completed", h.setCompleted, noContent)

	huma.Get(api, "/learningpaths/links", h.links)
	huma.Get(api, "/learningpaths/books", h.books)
	huma.Get(api, "/learningpaths/feed-items", h.feedItems)

	const connection = "/learningpaths/todoist/connection"
	huma.Get(api, "/learningpaths/todoist", h.todoist)
	huma.Post(api, connection, h.connect)
	huma.Delete(api, connection, h.disconnect, noContent)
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

// failed answers with what went wrong.
func (h *Handler) failed(ctx context.Context, err error) error {
	var own *app.HTTPError
	if errors.As(err, &own) {
		return huma.NewError(http.StatusUnprocessableEntity, own.Message)
	}
	return h.errors.Answer(ctx, err)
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

// ID is the address of one path or item.
type ID struct {
	ID string `path:"id"`
}
