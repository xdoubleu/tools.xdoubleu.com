package alerts

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
	"tools.xdoubleu.com/platform/api/rest"
)

// TodoHook is a Todos generic webhook endpoint. It never carries its token.
type TodoHook struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	CreatedAt time.Time `json:"createdAt"`
}

type HookFields struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	// Required to create; empty keeps the stored token on update.
	Token string `json:"token,omitempty"`
}

type hooksAnswer struct {
	Body []TodoHook `nullable:"false"`
}

type hookAnswer struct{ Body TodoHook }

type HookPath struct {
	ID string `path:"id"`
}

type newHook struct {
	Body struct {
		HookFields
		// Chosen by the caller, so sending the same hook again adds nothing.
		ID *uuid.UUID `json:"id,omitempty" format:"uuid"`
	}
}

type changedHook struct {
	HookPath
	Body HookFields
}

func hookFrom(h domain.TodoHook) TodoHook {
	return TodoHook{
		ID: h.ID, Name: h.Name, URL: h.URL, CreatedAt: h.CreatedAt.UTC(),
	}
}

func (a *Alerts) hooksRoutes(api huma.API) {
	huma.Get(api, "/alerts/todos-hooks", a.listHooks)
	huma.Post(api, "/alerts/todos-hooks", a.createHook, created)
	huma.Put(api, "/alerts/todos-hooks/{id}", a.updateHook)
	huma.Delete(api, "/alerts/todos-hooks/{id}", a.deleteHook, noContent)
}

func (a *Alerts) hookErrors() rest.Errors {
	return rest.NewErrors(a.Logger,
		rest.Status{Err: domain.ErrInvalid, Status: http.StatusUnprocessableEntity},
	)
}

func (a *Alerts) listHooks(
	ctx context.Context, _ *struct{},
) (*hooksAnswer, error) {
	hooks, err := a.store.ListTodoHooks(ctx)
	if err != nil {
		return nil, a.hookErrors().Answer(ctx, err)
	}
	out := make([]TodoHook, len(hooks))
	for i, h := range hooks {
		out[i] = hookFrom(h)
	}
	return &hooksAnswer{Body: out}, nil
}

func (a *Alerts) createHook(
	ctx context.Context, in *newHook,
) (*hookAnswer, error) {
	name, rawURL, token, err := domain.NormalizeTodoHook(
		in.Body.Name, in.Body.URL, in.Body.Token, true,
	)
	if err != nil {
		return nil, a.hookErrors().Answer(ctx, err)
	}
	id := uuid.NullUUID{UUID: uuid.Nil, Valid: false}
	if in.Body.ID != nil {
		id = uuid.NullUUID{UUID: *in.Body.ID, Valid: true}
	}
	hook, err := a.store.CreateTodoHook(ctx, id, name, rawURL, token)
	if err != nil {
		return nil, a.hookErrors().Answer(ctx, err)
	}
	return &hookAnswer{Body: hookFrom(hook)}, nil
}

func (a *Alerts) updateHook(
	ctx context.Context, in *changedHook,
) (*hookAnswer, error) {
	name, rawURL, token, err := domain.NormalizeTodoHook(
		in.Body.Name, in.Body.URL, in.Body.Token, false,
	)
	if err != nil {
		return nil, a.hookErrors().Answer(ctx, err)
	}
	hook, err := a.store.UpdateTodoHook(ctx, idOf(in.ID), name, rawURL, token)
	if err != nil {
		return nil, a.hookErrors().Answer(ctx, err)
	}
	return &hookAnswer{Body: hookFrom(hook)}, nil
}

func (a *Alerts) deleteHook(
	ctx context.Context, in *HookPath,
) (*struct{}, error) {
	if err := a.store.DeleteTodoHook(ctx, idOf(in.ID)); err != nil {
		return nil, a.hookErrors().Answer(ctx, err)
	}
	return nil, nil //nolint:nilnil // no content
}
