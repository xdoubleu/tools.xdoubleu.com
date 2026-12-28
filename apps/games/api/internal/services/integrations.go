package services

import (
	"context"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
)

// IntegrationsService manages a user's integration settings (Steam user ID).
type IntegrationsService struct {
	repo IntegrationsStore
}

func (s *IntegrationsService) Get(
	ctx context.Context,
	userID string,
) (domain.UserIntegrations, error) {
	return s.repo.Get(ctx, userID)
}

func (s *IntegrationsService) Save(
	ctx context.Context,
	i domain.UserIntegrations,
) error {
	return s.repo.Upsert(ctx, i)
}

// SteamPlayers returns who has linked a Steam account.
func (s *IntegrationsService) SteamPlayers(ctx context.Context) ([]string, error) {
	return s.repo.SteamPlayers(ctx)
}
