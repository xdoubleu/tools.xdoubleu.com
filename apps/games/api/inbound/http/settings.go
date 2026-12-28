package http

import (
	"context"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
)

func (h *Handler) settings(
	ctx context.Context, _ *struct{},
) (*answer[Settings], error) {
	return one(ctx, h, func(i domain.UserIntegrations) Settings {
		return Settings{SteamUserID: i.SteamUserID}
	})(h.services.Integrations.Get(ctx, owner(ctx)))
}

type changedSettings struct{ Body Settings }

func (h *Handler) saveSettings(
	ctx context.Context, in *changedSettings,
) (*struct{}, error) {
	err := h.services.Integrations.Save(ctx, domain.UserIntegrations{
		UserID: owner(ctx), SteamUserID: in.Body.SteamUserID,
	})
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return nil, nil //nolint:nilnil // no content
}
