package http

import (
	"context"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
)

// Webhook is a named inbound hook; its token is only shown when created or
// rotated.
type Webhook struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"projectId"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt" format:"date-time"`
}

// CreatedWebhook carries a webhook and its bearer token.
type CreatedWebhook struct {
	Webhook
	Token string `json:"token"`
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

func createdWebhookFrom(w domain.Webhook, token string) CreatedWebhook {
	return CreatedWebhook{Webhook: webhookFrom(w), Token: token}
}

func (h *Handler) webhooks(api huma.API) {
	huma.Get(api, "/todos/webhooks", h.listWebhooks)
	huma.Post(api, "/todos/webhooks", h.createWebhook, created)
	huma.Put(api, "/todos/webhooks/{id}", h.updateWebhook)
	huma.Post(api, "/todos/webhooks/{id}/rotate", h.rotateWebhook)
	huma.Delete(api, "/todos/webhooks/{id}", h.deleteWebhook, noContent)
}

// Hooks adds the public ingest route; its bearer token is the only gate.
func (h *Handler) Hooks(api huma.API) {
	huma.Post(api, "/todos/hooks/{id}", h.ingestWebhook)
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
		// Chosen by the caller, so sending the same hook again adds nothing.
		ID *uuid.UUID `json:"id,omitempty" format:"uuid"`
	}
}

func (h *Handler) createWebhook(
	ctx context.Context, in *newWebhook,
) (*answer[CreatedWebhook], error) {
	hook, token, err := h.todos.CreateWebhook(
		ctx, owner(ctx), optional(in.Body.ID), in.Body.ProjectID, in.Body.Name,
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[CreatedWebhook]{Body: createdWebhookFrom(hook, token)}, nil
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

func (h *Handler) rotateWebhook(
	ctx context.Context, in *Path,
) (*answer[CreatedWebhook], error) {
	hook, token, err := h.todos.RotateWebhook(ctx, owner(ctx), idOf(in.ID))
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[CreatedWebhook]{Body: createdWebhookFrom(hook, token)}, nil
}

func (h *Handler) deleteWebhook(ctx context.Context, in *Path) (*struct{}, error) {
	return h.nothing(ctx, h.todos.DeleteWebhook(ctx, owner(ctx), idOf(in.ID)))
}

type hookDelivery struct {
	Path

	Authorization string `header:"Authorization"`
	Body          domain.WebhookEnvelope
}

func (h *Handler) ingestWebhook(
	ctx context.Context, in *hookDelivery,
) (*answer[Ingested], error) {
	token, ok := strings.CutPrefix(in.Authorization, "Bearer ")
	if !ok {
		token = ""
	}
	task, comment, wasCreated, err := h.todos.IngestWebhook(
		ctx, idOf(in.ID), token, in.Body,
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	body := Ingested{Created: wasCreated, Task: taskFrom(task), Comment: nil}
	if comment != nil {
		c := commentFrom(*comment)
		body.Comment = &c
	}
	return &answer[Ingested]{Body: body}, nil
}
