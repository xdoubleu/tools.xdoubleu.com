package rpc

import (
	"context"

	"connectrpc.com/connect/v2"

	gamesv1 "tools.xdoubleu.com/gen/games/v1"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	"tools.xdoubleu.com/platform/api/connecttools"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
)

func (h *Handler) GetIntegrations(
	ctx context.Context,
	_ *gamesv1.GetIntegrationsRequest,
) (*gamesv1.GetIntegrationsResponse, error) {
	user := contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
	if user == nil {
		return nil, connect.NewError(
			connect.CodeUnauthenticated,
			"unauthorized",
		)
	}

	steamID, err := h.accounts.SteamID(ctx, user.ID)
	if err != nil {
		return nil, connecttools.MapError(err)
	}

	return &gamesv1.GetIntegrationsResponse{
		Integrations: &gamesv1.Integrations{
			SteamUserId: steamID,
		},
	}, nil
}
