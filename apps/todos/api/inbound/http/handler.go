// Package http serves the API of Todos.
package http

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/services"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/contexttools"
	"tools.xdoubleu.com/common/api/rest"
)

// Handler serves someone's own tasks, projects and labels.
type Handler struct {
	todos        *services.TodosService
	errors       rest.Errors
	boardHookKey string
}

// New returns the handler on the service's rules.
func New(
	todos *services.TodosService, logger *slog.Logger, boardHookKey string,
) *Handler {
	return &Handler{
		todos: todos,
		errors: rest.NewErrors(logger,
			rest.Status{Err: services.ErrInvalid, Status: http.StatusUnprocessableEntity},
		),
		boardHookKey: boardHookKey,
	}
}

// Owned adds the routes, which all act on the visitor's own data.
func (h *Handler) Owned(api huma.API) {
	h.tasks(api)
	h.subtasks(api)
	h.sections(api)
	h.comments(api)
	h.webhooks(api)
	h.tags(api, "/projects", tagRules{
		list: h.todos.ListProjects, create: h.todos.CreateProject,
		update: h.todos.UpdateProject, remove: h.todos.DeleteProject,
	})
	h.tags(api, "/labels", tagRules{
		list: h.todos.ListLabels, create: h.todos.CreateLabel,
		update: h.todos.UpdateLabel, remove: h.todos.DeleteLabel,
	})
}

type answer[T any] struct{ Body T }

type answers[T any] struct {
	Body []T `nullable:"false"`
}

// Path is the address of one thing.
type Path struct {
	ID string `path:"id"`
}

func created(op *huma.Operation)   { op.DefaultStatus = http.StatusCreated }
func noContent(op *huma.Operation) { op.DefaultStatus = http.StatusNoContent }

// visitor is who is signed in.
func visitor(ctx context.Context) string {
	return contexttools.GetValue[shareddomain.User](
		ctx, constants.UserContextKey,
	).ID
}

// owner is whose data the request acts on: the signed-in person. Shared
// projects, such as the Factory board, are reached through the project's group
// access instead of switching owners.
func owner(ctx context.Context) string {
	return visitor(ctx)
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

// nothing answers that it is done, or with what went wrong.
func (h *Handler) nothing(ctx context.Context, err error) (*struct{}, error) {
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return nil, nil //nolint:nilnil // no content
}
