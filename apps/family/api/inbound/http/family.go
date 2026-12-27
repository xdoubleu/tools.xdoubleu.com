// Package http serves the API of Family: to visitors, and to the apps that need
// to know who shares with whom.
package http

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/family/api/internal/domain"
	"tools.xdoubleu.com/apps/family/api/internal/services"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/rest"
)

// Handler answers for the families.
type Handler struct {
	families *services.Families
	errors   rest.Errors
}

// New returns the handler on the rules.
func New(families *services.Families, logger *slog.Logger) *Handler {
	return &Handler{families: families, errors: rest.NewErrors(logger,
		rest.Status{Err: domain.ErrEmail, Status: http.StatusUnprocessableEntity},
		rest.Status{Err: domain.ErrTooManyInvites, Status: http.StatusConflict},
	)}
}

// ForVisitors adds the routes for someone's own family.
func (h *Handler) ForVisitors(api huma.API) {
	huma.Get(api, "/family", h.overview)
	huma.Delete(api, "/family/me", h.leave)
	huma.Post(api, "/invites", h.invite)
	huma.Delete(api, "/invites/{id}", h.withdraw)
	huma.Put(api, "/received/{id}/accepted", h.accept)
	huma.Delete(api, "/received/{id}", h.decline)
}

func visitor(ctx context.Context) services.Person {
	user := contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
	return services.Person{ID: user.ID, Email: user.Email}
}

// Overview is the visitor's family, and the invites to it and to them.
type Overview struct {
	Members []Member `json:"members" nullable:"false"`
	// Open invites to this family.
	Sent []SentInvite `json:"sent" nullable:"false"`
	// Open invites to the visitor.
	Received []ReceivedInvite `json:"received" nullable:"false"`
	// Invites arrive at an email address that Pocket ID has verified.
	CanBeInvited bool `json:"canBeInvited"`
}

// Member is someone in the family.
type Member struct {
	ID  string `json:"id"`
	You bool   `json:"you"`
}

// SentInvite waits for an answer from whoever has the address.
type SentInvite struct {
	ID    uuid.UUID `json:"id"    format:"uuid"`
	Email string    `json:"email"`
}

// ReceivedInvite waits for the visitor's answer.
type ReceivedInvite struct {
	ID uuid.UUID `json:"id" format:"uuid"`
	// Who sent it.
	FromID string `json:"fromId"`
}

type overview struct{ Body Overview }

func (h *Handler) overview(ctx context.Context, _ *struct{}) (*overview, error) {
	who := visitor(ctx)
	seen, err := h.families.Overview(ctx, who)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	out := Overview{
		Members:      make([]Member, len(seen.Members)),
		Sent:         make([]SentInvite, len(seen.Sent)),
		Received:     make([]ReceivedInvite, len(seen.Received)),
		CanBeInvited: who.Email != "",
	}
	for i, id := range seen.Members {
		out.Members[i] = Member{ID: id, You: id == who.ID}
	}
	for i, invite := range seen.Sent {
		out.Sent[i] = SentInvite{ID: invite.ID, Email: invite.Email}
	}
	for i, invite := range seen.Received {
		out.Received[i] = ReceivedInvite{ID: invite.ID, FromID: invite.FromUserID}
	}
	return &overview{Body: out}, nil
}

type newInvite struct {
	Body struct {
		Email string `json:"email" maxLength:"254"`
	}
}

func (h *Handler) invite(ctx context.Context, in *newInvite) (*struct{}, error) {
	return h.done(ctx, h.families.Invite(ctx, visitor(ctx), in.Body.Email))
}

// InvitePath is the address of an invite.
type InvitePath struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

func (h *Handler) withdraw(ctx context.Context, in *InvitePath) (*struct{}, error) {
	return h.done(ctx, h.families.Withdraw(ctx, visitor(ctx), in.ID))
}

func (h *Handler) accept(ctx context.Context, in *InvitePath) (*struct{}, error) {
	return h.done(ctx, h.families.Accept(ctx, visitor(ctx), in.ID))
}

func (h *Handler) decline(ctx context.Context, in *InvitePath) (*struct{}, error) {
	return h.done(ctx, h.families.Decline(ctx, visitor(ctx), in.ID))
}

func (h *Handler) leave(ctx context.Context, _ *struct{}) (*struct{}, error) {
	return h.done(ctx, h.families.Leave(ctx, visitor(ctx)))
}

func (h *Handler) done(ctx context.Context, err error) (*struct{}, error) {
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return nil, nil //nolint:nilnil // huma then answers without content
}
