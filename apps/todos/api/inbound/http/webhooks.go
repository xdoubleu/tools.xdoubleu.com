package http

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/apps/todos/api/internal/services"
)

// Webhook is a named inbound hook owned by a person and bound to a project. Its
// URL, with the Pocket ID token in it, is shown only when it is made.
type Webhook struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"projectId"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt" format:"date-time"`
}

// StartedWebhook is where the visitor goes to Pocket ID to make a hook key.
type StartedWebhook struct {
	URL string `json:"url"`
}

// FinishedWebhook carries the new hook and where it receives deliveries, with
// the Pocket ID token in the path.
type FinishedWebhook struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Path      string `json:"path"`
}

// Ingested is the answer to a webhook delivery.
type Ingested struct {
	Created bool     `json:"created"`
	Task    Task     `json:"task"`
	Comment *Comment `json:"comment,omitempty"`
}

func webhookFrom(w domain.Webhook) Webhook {
	return Webhook{
		ID:        w.ID,
		ProjectID: w.ProjectID,
		Name:      w.Name,
		CreatedAt: w.CreatedAt,
	}
}

func finishedWebhookFrom(key services.HookKey) FinishedWebhook {
	return FinishedWebhook{
		ID:        key.Hook.ID,
		ProjectID: key.Hook.ProjectID,
		Path:      "/webhooks/" + key.Token + "/" + key.Hook.ID,
	}
}

func (h *Handler) webhooks(api huma.API) {
	huma.Get(api, "/webhooks", h.listWebhooks)
	huma.Post(api, "/webhooks/start", h.startWebhook)
	huma.Post(api, "/webhooks/finish", h.finishWebhook)
	huma.Put(api, "/webhooks/{id}", h.updateWebhook)
	huma.Delete(api, "/webhooks/{id}", h.deleteWebhook, noContent)
}

// Hooks adds the ingest route; the gateway checks the Pocket ID hook key and
// says who it belongs to.
func (h *Handler) Hooks(api huma.API) {
	huma.Post(api, "/webhooks/{id}", h.ingestWebhook)
}

type webhookQuery struct {
	// Only hooks of this project.
	ProjectID uuid.UUID `query:"projectId" format:"uuid"`
}

func (h *Handler) listWebhooks(
	ctx context.Context, in *webhookQuery,
) (*answers[Webhook], error) {
	return many(ctx, h, webhookFrom)(h.todos.ListWebhooks(
		ctx, owner(ctx),
		uuid.NullUUID{UUID: in.ProjectID, Valid: in.ProjectID != uuid.Nil},
	))
}

type newWebhook struct {
	Body struct {
		Name      string    `json:"name"`
		ProjectID uuid.UUID `json:"projectId" format:"uuid"`
	}
}

func (h *Handler) startWebhook(
	ctx context.Context, in *newWebhook,
) (*answer[StartedWebhook], error) {
	url, err := h.todos.StartWebhook(
		ctx, owner(ctx), in.Body.ProjectID, in.Body.Name,
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[StartedWebhook]{Body: StartedWebhook{URL: url}}, nil
}

type finishWebhook struct {
	Body struct {
		State string `json:"state"`
		Code  string `json:"code"`
	}
}

func (h *Handler) finishWebhook(
	ctx context.Context, in *finishWebhook,
) (*answer[FinishedWebhook], error) {
	key, err := h.todos.FinishWebhook(
		ctx, in.Body.State, in.Body.Code, owner(ctx),
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[FinishedWebhook]{Body: finishedWebhookFrom(key)}, nil
}

type changedWebhook struct {
	Path

	Body struct {
		Name string `json:"name"`
	}
}

func (h *Handler) updateWebhook(
	ctx context.Context, in *changedWebhook,
) (*answer[Webhook], error) {
	return one(ctx, h, webhookFrom)(h.todos.UpdateWebhook(
		ctx, owner(ctx), idOf(in.ID), in.Body.Name,
	))
}

func (h *Handler) deleteWebhook(ctx context.Context, in *Path) (*struct{}, error) {
	return h.nothing(ctx, h.todos.DeleteWebhook(ctx, owner(ctx), idOf(in.ID)))
}

type hookDelivery struct {
	Path

	Body domain.WebhookEnvelope
}

func (h *Handler) ingestWebhook(
	ctx context.Context, in *hookDelivery,
) (*answer[Ingested], error) {
	task, comment, wasCreated, err := h.todos.IngestWebhook(
		ctx, owner(ctx), idOf(in.ID), in.Body,
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[Ingested]{Body: ingestedFrom(task, comment, wasCreated)}, nil
}

func ingestedFrom(
	task domain.Task, comment *domain.Comment, wasCreated bool,
) Ingested {
	body := Ingested{Created: wasCreated, Task: taskFrom(task), Comment: nil}
	if comment != nil {
		c := commentFrom(*comment)
		body.Comment = &c
	}
	return body
}
