package http

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
)

// tagRules are the service's rules for projects, or those for labels.
type tagRules struct {
	list   func(ctx context.Context, userID string) ([]domain.Tag, error)
	create func(
		ctx context.Context, userID string, id uuid.NullUUID, name, color string,
	) (domain.Tag, error)
	update func(
		ctx context.Context, userID string, id uuid.UUID, name, color string,
	) (domain.Tag, error)
	remove func(ctx context.Context, userID string, id uuid.UUID) error
}

type newTag struct {
	Body struct {
		TagFields

		// Chosen by the caller, so sending the same one again adds nothing.
		ID *uuid.UUID `json:"id,omitempty" format:"uuid"`
	}
}

type changedTag struct {
	Path

	Body TagFields
}

// tags adds the routes for projects or labels, which differ only in their rules.
func (h *Handler) tags(api huma.API, path string, rules tagRules) {
	huma.Get(api, path, func(
		ctx context.Context, _ *struct{},
	) (*answers[Tag], error) {
		return many(ctx, h, tagFrom)(rules.list(ctx, owner(ctx)))
	})
	huma.Post(api, path, func(
		ctx context.Context, in *newTag,
	) (*answer[Tag], error) {
		return one(ctx, h, tagFrom)(rules.create(
			ctx, owner(ctx), optional(in.Body.ID), in.Body.Name, in.Body.Color,
		))
	}, created)
	huma.Put(api, path+"/{id}", func(
		ctx context.Context, in *changedTag,
	) (*answer[Tag], error) {
		return one(ctx, h, tagFrom)(rules.update(
			ctx, owner(ctx), idOf(in.ID), in.Body.Name, in.Body.Color,
		))
	})
	huma.Delete(api, path+"/{id}", func(
		ctx context.Context, in *Path,
	) (*struct{}, error) {
		return h.nothing(ctx, rules.remove(ctx, owner(ctx), idOf(in.ID)))
	}, noContent)
}
