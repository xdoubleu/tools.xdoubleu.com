package http

import (
	"context"
	"crypto/subtle"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/platform/api/factoryboard"
)

// minBoardHookKeyLength is the shortest BOARD_HOOK_KEY accepted.
const minBoardHookKeyLength = 32

// BoardHooks adds the public inbound route for the system board's deploy-time
// hook key. Todos checks the key itself, since no person signs in.
func (h *Handler) BoardHooks(api huma.API) {
	huma.Post(api, "/board-hooks/{token}/{id}", h.ingestBoardHook)
}

type boardHookDelivery struct {
	Token string `path:"token"`
	ID    string `path:"id"`

	Body domain.WebhookEnvelope
}

func (h *Handler) ingestBoardHook(
	ctx context.Context, in *boardHookDelivery,
) (*answer[Ingested], error) {
	if !h.validBoardHookKey(in.Token) {
		return nil, huma.NewError(http.StatusUnauthorized, "unauthorized")
	}
	task, comment, wasCreated, err := h.todos.IngestWebhook(
		ctx, factoryboard.Owner, idOf(in.ID), in.Body,
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[Ingested]{Body: ingestedFrom(task, comment, wasCreated)}, nil
}

func (h *Handler) validBoardHookKey(token string) bool {
	key := h.boardHookKey
	if len(key) < minBoardHookKeyLength {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(key)) == 1
}
