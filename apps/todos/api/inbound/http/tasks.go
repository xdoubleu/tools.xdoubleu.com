package http

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
)

func (h *Handler) tasks(api huma.API) {
	huma.Get(api, "/todos/tasks", h.listTasks)
	huma.Post(api, "/todos/tasks", h.createTask, created)
	huma.Get(api, "/todos/tasks/{id}", h.getTask)
	huma.Put(api, "/todos/tasks/{id}", h.updateTask)
	huma.Delete(api, "/todos/tasks/{id}", h.deleteTask, noContent)
	huma.Put(api, "/todos/tasks/{id}/done", h.setDone)
	huma.Post(api, "/todos/quick-add", h.quickAdd, created)
	// A post, though it stores nothing: addresses end up in logs.
	huma.Post(api, "/todos/quick-add/preview", h.preview)
}

type taskQuery struct {
	View string `query:"view" enum:"open,inbox,today,upcoming,done" default:"open"`
	// Only tasks of this project.
	ProjectID uuid.UUID `query:"projectId" format:"uuid"`
	// Only tasks with this label.
	LabelID uuid.UUID `query:"labelId" format:"uuid"`
	// The visitor's own day, for today and upcoming; without one it is UTC's.
	Today Day `query:"today" format:"date"`
}

func viewOf(name string) domain.View {
	switch name {
	case "inbox":
		return domain.ViewInbox
	case "today":
		return domain.ViewToday
	case "upcoming":
		return domain.ViewUpcoming
	case "done":
		return domain.ViewDone
	}
	return domain.ViewOpen
}

func (h *Handler) listTasks(
	ctx context.Context, in *taskQuery,
) (*answers[Task], error) {
	return many(ctx, h, taskFrom)(h.todos.ListTasks(ctx, owner(ctx), domain.TaskFilter{
		View:      viewOf(in.View),
		ProjectID: uuid.NullUUID{UUID: in.ProjectID, Valid: in.ProjectID != uuid.Nil},
		LabelID:   uuid.NullUUID{UUID: in.LabelID, Valid: in.LabelID != uuid.Nil},
		Today:     time.Time(in.Today),
	}))
}

type newTask struct {
	Body struct {
		TaskFields

		// Chosen by the caller, so sending the same task again adds nothing.
		ID *uuid.UUID `json:"id,omitempty" format:"uuid"`
	}
}

func (h *Handler) createTask(
	ctx context.Context, in *newTask,
) (*answer[Task], error) {
	return one(ctx, h, taskFrom)(h.todos.CreateTask(
		ctx, owner(ctx), optional(in.Body.ID), in.Body.input(),
	))
}

func (h *Handler) getTask(ctx context.Context, in *Path) (*answer[Task], error) {
	return one(ctx, h, taskFrom)(h.todos.GetTask(ctx, owner(ctx), idOf(in.ID)))
}

type changedTask struct {
	Path

	// Replaces every field: what is left out is emptied.
	Body TaskFields
}

func (h *Handler) updateTask(
	ctx context.Context, in *changedTask,
) (*answer[Task], error) {
	return one(ctx, h, taskFrom)(h.todos.UpdateTask(
		ctx, owner(ctx), idOf(in.ID), in.Body.input(),
	))
}

func (h *Handler) deleteTask(ctx context.Context, in *Path) (*struct{}, error) {
	return h.nothing(ctx, h.todos.DeleteTask(ctx, owner(ctx), idOf(in.ID)))
}

type doneTask struct {
	Path

	Body struct {
		// Completing a repeating task also adds the next one.
		Done bool `json:"done"`
	}
}

func (h *Handler) setDone(ctx context.Context, in *doneTask) (*answer[Task], error) {
	return one(ctx, h, taskFrom)(h.todos.SetTaskDone(
		ctx, owner(ctx), idOf(in.ID), in.Body.Done,
	))
}

// QuickLine is a task as typed on one line.
type QuickLine struct {
	// Such as "Pay rent tomorrow #home @bills p1 !friday".
	Text string `json:"text"`
	// The visitor's own day; without one it is UTC's.
	Today *Day `json:"today,omitempty" format:"date"`
}

func (l QuickLine) today() time.Time {
	if l.Today == nil {
		return time.Time{}
	}
	return time.Time(*l.Today)
}

type quickPreview struct{ Body QuickLine }

func (h *Handler) preview(
	_ context.Context, in *quickPreview,
) (*answer[Parsed], error) {
	parsed := h.todos.ParseQuickAdd(in.Body.Text, in.Body.today())
	return &answer[Parsed]{Body: parsedFrom(parsed)}, nil
}

type newQuickTask struct {
	// Projects and labels that don't exist yet are added.
	Body struct {
		QuickLine

		// Chosen by the caller, so sending the same task again adds nothing.
		ID *uuid.UUID `json:"id,omitempty" format:"uuid"`
	}
}

func (h *Handler) quickAdd(
	ctx context.Context, in *newQuickTask,
) (*answer[Task], error) {
	return one(ctx, h, taskFrom)(h.todos.QuickAdd(
		ctx, owner(ctx), optional(in.Body.ID), in.Body.Text, in.Body.today(),
	))
}
