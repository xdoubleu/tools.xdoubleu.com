package http

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/trains/api/internal/domain"
)

func (h *Handler) listCommutes(
	ctx context.Context, _ *struct{},
) (*list[Commute], error) {
	commutes, err := h.svc.SavedCommutes.List(ctx, user(ctx))
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &list[Commute]{Body: mapped(commutes, commuteFrom)}, nil
}

type newCommute struct {
	Body struct {
		Label         string `json:"label"`
		OriginID      string `json:"originId"`
		DestinationID string `json:"destinationId"`
	}
}

func (h *Handler) createCommute(
	ctx context.Context, in *newCommute,
) (*answer[Commute], error) {
	return h.commute(ctx)(h.svc.SavedCommutes.Create(
		ctx, user(ctx), in.Body.Label, in.Body.OriginID, in.Body.DestinationID,
	))
}

// CommutePath is the address of one of the visitor's commutes.
type CommutePath struct {
	ID string `path:"id"`
}

type changedCommute struct {
	CommutePath

	Body struct {
		Label string `json:"label"`
		// Ascending order in the list.
		Position int `json:"position"`
	}
}

func (h *Handler) updateCommute(
	ctx context.Context, in *changedCommute,
) (*answer[Commute], error) {
	return h.commute(ctx)(h.svc.SavedCommutes.Update(
		ctx, user(ctx), idOf(in.ID), in.Body.Label, in.Body.Position,
	))
}

func (h *Handler) commute(
	ctx context.Context,
) func(domain.SavedCommute, error) (*answer[Commute], error) {
	return func(commute domain.SavedCommute, err error) (*answer[Commute], error) {
		if err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		return &answer[Commute]{Body: commuteFrom(commute)}, nil
	}
}

func (h *Handler) deleteCommute(
	ctx context.Context, in *CommutePath,
) (*struct{}, error) {
	if err := h.svc.SavedCommutes.Delete(ctx, user(ctx), idOf(in.ID)); err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return nil, nil //nolint:nilnil // no content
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
