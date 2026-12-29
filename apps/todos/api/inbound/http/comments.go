package http

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) comments(api huma.API) {
	huma.Get(api, "/todos/tasks/{id}/comments", h.listComments)
	huma.Post(api, "/todos/tasks/{id}/comments", h.addComment, created)
}

func (h *Handler) listComments(
	ctx context.Context, in *Path,
) (*answers[Comment], error) {
	return many(ctx, h, commentFrom)(h.todos.ListComments(
		ctx, owner(ctx), idOf(in.ID),
	))
}

type newComment struct {
	Path

	Body struct {
		Body string `json:"body"`
	}
}

func (h *Handler) addComment(
	ctx context.Context, in *newComment,
) (*answer[Comment], error) {
	uid := owner(ctx)
	return one(ctx, h, commentFrom)(h.todos.AddComment(
		ctx, uid, idOf(in.ID), uid, in.Body.Body,
	))
}
