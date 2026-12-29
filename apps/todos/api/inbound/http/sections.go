package http

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

func (h *Handler) sections(api huma.API) {
	huma.Get(api, "/todos/sections", h.listSections)
	huma.Post(api, "/todos/sections", h.createSection, created)
	huma.Put(api, "/todos/sections/{id}", h.updateSection)
	huma.Delete(api, "/todos/sections/{id}", h.deleteSection, noContent)
}

type sectionQuery struct {
	// Only sections of this project.
	ProjectID uuid.UUID `query:"projectId" format:"uuid"`
}

func (h *Handler) listSections(
	ctx context.Context, in *sectionQuery,
) (*answers[Section], error) {
	return many(ctx, h, sectionFrom)(h.todos.ListSections(
		ctx, owner(ctx),
		uuid.NullUUID{UUID: in.ProjectID, Valid: in.ProjectID != uuid.Nil},
	))
}

type newSection struct {
	Body struct {
		Name      string    `json:"name"`
		ProjectID uuid.UUID `json:"projectId" format:"uuid"`
		Position  int       `json:"position,omitempty"`
		// Chosen by the caller, so sending the same section again adds nothing.
		ID *uuid.UUID `json:"id,omitempty" format:"uuid"`
	}
}

func (h *Handler) createSection(
	ctx context.Context, in *newSection,
) (*answer[Section], error) {
	return one(ctx, h, sectionFrom)(h.todos.CreateSection(
		ctx, owner(ctx), optional(in.Body.ID), in.Body.ProjectID,
		in.Body.Name, in.Body.Position,
	))
}

type changedSection struct {
	Path

	Body struct {
		Name string `json:"name"`
		// Left out keeps the section's current position.
		Position *int `json:"position,omitempty"`
	}
}

func (h *Handler) updateSection(
	ctx context.Context, in *changedSection,
) (*answer[Section], error) {
	id := idOf(in.ID)
	var position int
	if in.Body.Position != nil {
		position = *in.Body.Position
	} else {
		current, err := h.todos.GetSection(ctx, owner(ctx), id)
		if err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		position = current.Position
	}
	return one(ctx, h, sectionFrom)(h.todos.UpdateSection(
		ctx, owner(ctx), id, in.Body.Name, position,
	))
}

func (h *Handler) deleteSection(ctx context.Context, in *Path) (*struct{}, error) {
	return h.nothing(ctx, h.todos.DeleteSection(ctx, owner(ctx), idOf(in.ID)))
}
