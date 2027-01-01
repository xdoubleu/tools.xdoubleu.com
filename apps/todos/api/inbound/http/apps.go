package http

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
)

// ForApps adds what other apps that need Todos may ask on someone's behalf.
func (h *Handler) ForApps(api huma.API) {
	huma.Get(api, "/todos/people/{userId}/projects", h.appProjects)
	huma.Post(api, "/todos/people/{userId}/projects", h.appCreateProject, created)
	huma.Get(api, "/todos/people/{userId}/tasks", h.appTasks)
	huma.Post(api, "/todos/people/{userId}/tasks", h.appCreateTask, created)
	huma.Delete(api, "/todos/people/{userId}/tasks/{id}", h.appDeleteTask, noContent)
}

type personPath struct {
	UserID string `path:"userId"`
}

type appTaskPath struct {
	UserID string `path:"userId"`
	ID     string `path:"id"`
}

type appTaskQuery struct {
	UserID string `path:"userId"`

	ProjectID uuid.UUID `query:"projectId" format:"uuid"`
	View      string    `query:"view"                    enum:"open,done" default:"open"`
}

func (h *Handler) appProjects(
	ctx context.Context, in *personPath,
) (*answers[Tag], error) {
	return many(ctx, h, tagFrom)(h.todos.ListProjects(ctx, in.UserID))
}

type appNewProject struct {
	UserID string `path:"userId"`

	Body struct {
		Name  string `json:"name"`
		Color string `json:"color,omitempty"`
	}
}

func (h *Handler) appCreateProject(
	ctx context.Context, in *appNewProject,
) (*answer[Tag], error) {
	return one(ctx, h, tagFrom)(h.todos.CreateLockedProject(
		ctx, in.UserID, uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		in.Body.Name, in.Body.Color,
	))
}

func (h *Handler) appTasks(
	ctx context.Context, in *appTaskQuery,
) (*answers[Task], error) {
	view := domain.ViewOpen
	if in.View == "done" {
		view = domain.ViewDone
	}
	return many(ctx, h, taskFrom)(h.todos.ListTasks(ctx, in.UserID, domain.TaskFilter{
		View:      view,
		ProjectID: uuid.NullUUID{UUID: in.ProjectID, Valid: in.ProjectID != uuid.Nil},
		LabelID:   uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		Today:     time.Time{},
	}))
}

type appNewTask struct {
	UserID string `path:"userId"`

	Body struct {
		TaskFields

		// Chosen by the caller, so sending the same task again adds nothing.
		ID *uuid.UUID `json:"id,omitempty" format:"uuid"`
	}
}

func (h *Handler) appCreateTask(
	ctx context.Context, in *appNewTask,
) (*answer[Task], error) {
	return one(ctx, h, taskFrom)(h.todos.CreateTask(
		ctx, in.UserID, optional(in.Body.ID), in.Body.input(),
	))
}

func (h *Handler) appDeleteTask(
	ctx context.Context, in *appTaskPath,
) (*struct{}, error) {
	return h.nothing(ctx, h.todos.DeleteTask(ctx, in.UserID, idOf(in.ID)))
}
