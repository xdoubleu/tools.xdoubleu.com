package http

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

func (h *Handler) subtasks(api huma.API) {
	huma.Post(api, "/todos/tasks/{id}/subtasks", h.createSubtask, created)
	huma.Put(api, "/todos/subtasks/{id}", h.updateSubtask)
	huma.Delete(api, "/todos/subtasks/{id}", h.deleteSubtask, noContent)
}

type newSubtask struct {
	Path

	Body struct {
		Title string `json:"title"`
		// Chosen by the caller, so sending the same subtask again adds nothing.
		ID *uuid.UUID `json:"id,omitempty" format:"uuid"`
	}
}

func (h *Handler) createSubtask(
	ctx context.Context, in *newSubtask,
) (*answer[Subtask], error) {
	return one(ctx, h, subtaskFrom)(h.todos.CreateSubtask(
		ctx, owner(ctx), idOf(in.ID), optional(in.Body.ID), in.Body.Title,
	))
}

type changedSubtask struct {
	Path

	Body struct {
		Title string `json:"title"`
		Done  bool   `json:"done"`
	}
}

func (h *Handler) updateSubtask(
	ctx context.Context, in *changedSubtask,
) (*answer[Subtask], error) {
	return one(ctx, h, subtaskFrom)(h.todos.UpdateSubtask(
		ctx, owner(ctx), idOf(in.ID), in.Body.Title, in.Body.Done,
	))
}

func (h *Handler) deleteSubtask(ctx context.Context, in *Path) (*struct{}, error) {
	return h.nothing(ctx, h.todos.DeleteSubtask(ctx, owner(ctx), idOf(in.ID)))
}
