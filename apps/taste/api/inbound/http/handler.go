// Package http serves the API of Taste.
package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/taste/api/inbound/jobs"
	"tools.xdoubleu.com/apps/taste/api/internal/services"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	"tools.xdoubleu.com/platform/api/app"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/rest"
)

// JobRunner runs a job ahead of its schedule.
type JobRunner interface {
	ForceRun(id string)
}

// Handler serves someone's own taste, and that of their family's shared list.
type Handler struct {
	svc    *services.Services
	jobs   JobRunner
	errors rest.Errors
}

// New returns the handler on the services' rules; jobs writes what is refreshed.
func New(svc *services.Services, jobs JobRunner, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, jobs: jobs, errors: rest.NewErrors(
		logger,
		rest.Status{
			Err: services.ErrNotConfigured, Status: http.StatusServiceUnavailable,
		},
		rest.Status{Err: services.ErrUpstream, Status: http.StatusServiceUnavailable},
		rest.Status{Err: services.ErrNoProfile, Status: http.StatusConflict},
		rest.Status{Err: services.ErrPickNotFound, Status: http.StatusNotFound},
		rest.Status{Err: services.ErrBacklogItemNotFound, Status: http.StatusNotFound},
	)}
}

// Owned adds the routes, which all act on a list the visitor may use.
func (h *Handler) Owned(api huma.API) {
	huma.Get(api, "/taste/stats", h.stats)
	huma.Get(api, "/taste/events", h.events)
	huma.Get(api, "/taste/profile", h.profile)
	huma.Post(api, "/taste/profile/refresh", h.refreshProfile, noContent)

	huma.Get(api, "/taste/picks", h.picks)
	huma.Post(api, "/taste/picks/refresh", h.refreshPicks, noContent)
	huma.Put(api, "/taste/picks/email", h.setEmail, noContent)
	huma.Put(api, "/taste/picks/{id}/feedback", h.setFeedback)
	huma.Delete(api, "/taste/picks/{id}/feedback", h.clearFeedback)
	huma.Put(api, "/taste/picks/{id}/saved", h.save)
	huma.Delete(api, "/taste/picks/{id}/saved", h.unsave)
	huma.Post(api, "/taste/picks/{id}/accept", h.accept)
	huma.Post(api, "/taste/picks/{id}/seen", h.markSeen)

	huma.Get(api, "/taste/shows", h.shows)
	huma.Post(api, "/taste/shows", h.addShow, created)
	huma.Delete(api, "/taste/shows/{id}", h.removeShow, noContent)
	huma.Get(api, "/taste/search", h.searchShows)

	huma.Get(api, "/taste/backlog", h.backlog)
	huma.Put(api, "/taste/backlog/{app}/{id}/kept", h.keep, noContent)
}

type answer[T any] struct{ Body T }

type answers[T any] struct {
	Body []T `nullable:"false"`
}

func created(op *huma.Operation)   { op.DefaultStatus = http.StatusCreated }
func noContent(op *huma.Operation) { op.DefaultStatus = http.StatusNoContent }

// each makes a list of what the API tells about every item.
func each[From, To any](items []From, tell func(From) To) []To {
	out := make([]To, len(items))
	for i, item := range items {
		out[i] = tell(item)
	}
	return out
}

// visitor is who sent the request; the gate lets nobody through without.
func visitor(ctx context.Context) string {
	return contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey).ID
}

// ListQuery says whose list a request is about.
type ListQuery struct {
	List string `query:"list" enum:"mine,family" default:"mine"`
}

// scope is whose taste the request is about, and which apps it may read.
func (h *Handler) scope(ctx context.Context, q ListQuery) (services.Scope, error) {
	return h.svc.Scope.Resolve(ctx, visitor(ctx), q.List == "family")
}

// failed answers with what went wrong.
func (h *Handler) failed(ctx context.Context, err error) error {
	var own *app.HTTPError
	if errors.As(err, &own) {
		return huma.NewError(http.StatusUnprocessableEntity, own.Message)
	}
	return h.errors.Answer(ctx, err)
}

// refreshed starts the job that writes what was asked for, unless it was asked
// for too recently.
func (h *Handler) refreshed(ctx context.Context, accepted bool, err error) error {
	if err != nil {
		return h.failed(ctx, err)
	}
	if !accepted {
		return huma.NewError(http.StatusTooManyRequests, "refreshed too recently")
	}
	h.jobs.ForceRun(jobs.GenerateProfilesID)
	return nil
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
