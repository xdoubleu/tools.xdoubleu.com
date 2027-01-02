package games_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	games "tools.xdoubleu.com/apps/games/api"
	"tools.xdoubleu.com/apps/games/api/internal/gamestest"
	"tools.xdoubleu.com/apps/games/api/internal/services"
	"tools.xdoubleu.com/common/api/clients/connections"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
)

func TestGetIntegrationsConnected(t *testing.T) {
	i, err := testApp.GetIntegrations(context.Background(), userID)
	require.NoError(t, err)
	assert.Equal(t, gamestest.SteamID, i.SteamUserID)
}

func TestGetIntegrationsNotConnected(t *testing.T) {
	app := games.NewInner(
		t.Context(),
		sharedmocks.NewMockedAuthService(userID),
		testApp.Logger,
		testCfg,
		testDB,
		func(string) services.SteamClient { return nil },
		gamestest.SteamAccounts{Names: nil, Err: connections.ErrNotConnected},
	)
	i, err := app.GetIntegrations(t.Context(), userID)
	require.NoError(t, err)
	assert.Empty(t, i.SteamUserID)
}
