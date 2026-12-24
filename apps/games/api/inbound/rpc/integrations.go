package rpc

import (
	"context"
	"regexp"

	"connectrpc.com/connect/v2"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
	gamesv1 "tools.xdoubleu.com/gen/games/v1"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	"tools.xdoubleu.com/platform/api/connecttools"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
)

const steamUserIDMaxLen = 20

var numericOrEmptyRe = regexp.MustCompile(`^\d*$`)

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

	integrations, err := h.integrations.Get(ctx, user.ID)
	if err != nil {
		return nil, connecttools.MapError(err)
	}

	return &gamesv1.GetIntegrationsResponse{
		Integrations: &gamesv1.Integrations{
			SteamUserId: integrations.SteamUserID,
		},
	}, nil
}

func (h *Handler) SaveIntegrations(
	ctx context.Context,
	req *gamesv1.SaveIntegrationsRequest,
) (*gamesv1.SaveIntegrationsResponse, error) {
	user := contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
	if user == nil {
		return nil, connect.NewError(
			connect.CodeUnauthenticated,
			"unauthorized",
		)
	}

	if req.Integrations == nil {
		return nil, connect.NewError(
			connect.CodeInvalidArgument,
			"integrations required",
		)
	}

	i := req.Integrations
	if !numericOrEmptyRe.MatchString(i.SteamUserId) {
		return nil, connect.NewError(
			connect.CodeInvalidArgument,
			"steam_user_id must be numeric",
		)
	}
	if len(i.SteamUserId) > steamUserIDMaxLen {
		return nil, connect.NewError(
			connect.CodeInvalidArgument,
			"steam_user_id too long",
		)
	}

	if err := h.integrations.Save(ctx, domain.UserIntegrations{
		UserID:      user.ID,
		SteamUserID: i.SteamUserId,
	}); err != nil {
		return nil, connecttools.MapError(err)
	}

	return &gamesv1.SaveIntegrationsResponse{}, nil
}
