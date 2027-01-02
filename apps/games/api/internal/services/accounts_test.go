package services_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/games/api/internal/services"
	"tools.xdoubleu.com/common/api/clients/connections"
)

type fakeSteamAccounts struct {
	id     string
	people []string
	err    error
}

func (f fakeSteamAccounts) SteamID(context.Context, string) (string, error) {
	return f.id, f.err
}

func (f fakeSteamAccounts) SteamPlayers(context.Context) ([]string, error) {
	return f.people, f.err
}

func TestAccountsTreatNotConnectedAsNoAccount(t *testing.T) {
	s := services.NewAccountsService(fakeSteamAccounts{
		id: "", people: nil, err: connections.ErrNotConnected,
	})
	id, err := s.SteamID(t.Context(), "user")
	require.NoError(t, err)
	assert.Empty(t, id)
	players, err := s.SteamPlayers(t.Context())
	require.NoError(t, err)
	assert.Empty(t, players)
}

func TestAccountsSurfaceMissingKey(t *testing.T) {
	s := services.NewAccountsService(fakeSteamAccounts{
		id: "", people: nil, err: connections.ErrNoKey,
	})
	_, err := s.SteamID(t.Context(), "user")
	require.ErrorIs(t, err, connections.ErrNoKey)
	_, err = s.SteamPlayers(t.Context())
	require.ErrorIs(t, err, connections.ErrNoKey)
}

func TestAccountsReturnTokenAndPeople(t *testing.T) {
	s := services.NewAccountsService(fakeSteamAccounts{
		id: "76561198000000001", people: []string{"user"}, err: nil,
	})
	id, err := s.SteamID(t.Context(), "user")
	require.NoError(t, err)
	assert.Equal(t, "76561198000000001", id)
	players, err := s.SteamPlayers(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"user"}, players)
}
