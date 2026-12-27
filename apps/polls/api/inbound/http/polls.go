// Package http serves the API of Polls.
package http

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/polls/api/internal/domain"
	"tools.xdoubleu.com/apps/polls/api/internal/services"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/rest"
)

// Handler serves the owner's polls, and the ones shared by link.
type Handler struct {
	polls  *services.PollsService
	errors rest.Errors
}

// New returns the handler on the service's rules.
func New(polls *services.PollsService, logger *slog.Logger) *Handler {
	return &Handler{polls: polls, errors: rest.NewErrors(logger,
		rest.Status{Err: services.ErrInvalid, Status: http.StatusUnprocessableEntity},
		rest.Status{Err: domain.ErrWrongSecret, Status: http.StatusForbidden},
		rest.Status{Err: domain.ErrPollClosed, Status: http.StatusConflict},
		rest.Status{Err: domain.ErrPollFull, Status: http.StatusConflict},
	)}
}

type answer[T any] struct{ Body T }

// PollPath is the address of one of the owner's polls.
type PollPath struct {
	ID string `path:"id"`
}

// Owned adds the routes for someone's own polls.
func (h *Handler) Owned(api huma.API) {
	huma.Get(api, "/polls", h.list)
	huma.Post(api, "/polls", h.create, created)
	huma.Get(api, "/polls/{id}", h.get)
	huma.Put(api, "/polls/{id}/deadline", h.setDeadline)
	huma.Put(api, "/polls/{id}/closed", h.close)
}

func created(op *huma.Operation) { op.DefaultStatus = http.StatusCreated }

// owner is who sent the request; the gate lets nobody through without.
func owner(ctx context.Context) string {
	return contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey).ID
}

type pollList struct {
	Body []PollSummary `nullable:"false"`
}

func (h *Handler) list(ctx context.Context, _ *struct{}) (*pollList, error) {
	polls, err := h.polls.ListPolls(ctx, owner(ctx))
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	out := make([]PollSummary, len(polls))
	for i, p := range polls {
		out[i] = PollSummary{
			ID: p.ID, Title: p.Title, VoteCount: p.VoteCount,
			CreatedAt: p.CreatedAt.UTC(), Closed: h.polls.IsClosed(p),
		}
	}
	return &pollList{Body: out}, nil
}

type newPoll struct {
	Body struct {
		Title string `json:"title"`
		// The dates to vote on, each once.
		Options []time.Time `json:"options" nullable:"false"`
		// Voters then see counts, not each other's names.
		HideParticipants bool `json:"hideParticipants,omitempty"`
		// In the future; without one there is no deadline.
		ClosesAt *time.Time `json:"closesAt,omitempty"`
	}
}

func (h *Handler) create(ctx context.Context, in *newPoll) (*answer[Poll], error) {
	return h.answer(ctx)(h.polls.CreatePoll(
		ctx, owner(ctx), in.Body.Title, in.Body.HideParticipants,
		inUTC(in.Body.ClosesAt), in.Body.Options,
	))
}

func (h *Handler) get(ctx context.Context, in *PollPath) (*answer[Poll], error) {
	return h.answer(ctx)(h.polls.GetPoll(ctx, owner(ctx), idOf(in.ID)))
}

type deadline struct {
	PollPath

	Body struct {
		// In the future; leave it out to remove the deadline.
		ClosesAt *time.Time `json:"closesAt,omitempty"`
	}
}

func (h *Handler) setDeadline(
	ctx context.Context, in *deadline,
) (*answer[Poll], error) {
	return h.answer(ctx)(h.polls.SetDeadline(
		ctx, owner(ctx), idOf(in.ID), inUTC(in.Body.ClosesAt),
	))
}

func (h *Handler) close(ctx context.Context, in *PollPath) (*answer[Poll], error) {
	return h.answer(ctx)(h.polls.ClosePoll(ctx, owner(ctx), idOf(in.ID)))
}

func (h *Handler) answer(
	ctx context.Context,
) func(domain.Poll, error) (*answer[Poll], error) {
	return func(poll domain.Poll, err error) (*answer[Poll], error) {
		if err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		return &answer[Poll]{Body: pollFrom(poll, h.polls.IsClosed(poll))}, nil
	}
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
