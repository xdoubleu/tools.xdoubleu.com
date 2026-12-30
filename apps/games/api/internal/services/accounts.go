package services

import (
	"context"
	"errors"

	"tools.xdoubleu.com/platform/api/connections"
)

// SteamAccounts is where the Steam account of each person comes from.
type SteamAccounts interface {
	// SteamID returns the person's Steam account, or connections.ErrNotConnected.
	SteamID(ctx context.Context, userID string) (string, error)
	// SteamPlayers returns the people with a Steam account connected.
	SteamPlayers(ctx context.Context) ([]string, error)
}

// AccountsService reads people's Steam accounts from Connections.
type AccountsService struct {
	source SteamAccounts
}

// NewAccountsService returns the accounts read from source.
func NewAccountsService(source SteamAccounts) *AccountsService {
	return &AccountsService{source: source}
}

// SteamID returns the person's Steam account; not connected counts as none.
func (s *AccountsService) SteamID(
	ctx context.Context, userID string,
) (string, error) {
	if s.source == nil {
		return "", nil
	}
	id, err := s.source.SteamID(ctx, userID)
	if errors.Is(err, connections.ErrNotConnected) ||
		errors.Is(err, connections.ErrNoKey) {
		return "", nil
	}
	return id, err
}

// SteamPlayers returns the people with a Steam account connected.
func (s *AccountsService) SteamPlayers(ctx context.Context) ([]string, error) {
	if s.source == nil {
		return nil, nil
	}
	people, err := s.source.SteamPlayers(ctx)
	if errors.Is(err, connections.ErrNoKey) ||
		errors.Is(err, connections.ErrNotConnected) {
		return nil, nil
	}
	return people, err
}
