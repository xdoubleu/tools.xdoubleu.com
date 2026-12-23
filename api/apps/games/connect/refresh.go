package connect

import (
	"context"

	"tools.xdoubleu.com/apps/games/internal/jobs"
	gamesv1 "tools.xdoubleu.com/gen/games/v1"
)

// RefreshSteam starts a library sync.
func (h *Handler) RefreshSteam(
	_ context.Context,
	_ *gamesv1.RefreshSteamRequest,
) (*gamesv1.RefreshSteamResponse, error) {
	h.services.WebSocket.ForceRun(jobs.SteamJobID)
	return &gamesv1.RefreshSteamResponse{}, nil
}
