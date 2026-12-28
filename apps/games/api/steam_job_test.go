package games_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	games "tools.xdoubleu.com/apps/games/api"
	"tools.xdoubleu.com/apps/games/api/inbound/jobs"
	"tools.xdoubleu.com/kit/api/logging"
)

func TestSteamPlayersHaveASteamAccount(t *testing.T) {
	const player, other = "job-player", "job-no-steam"
	for id, steamID := range map[string]string{player: "123456", other: ""} {
		require.NoError(t, testApp.SaveIntegrations(
			t.Context(), id, games.Integrations{SteamUserID: steamID},
		))
	}

	players, err := testApp.TestSeeds().Services.Integrations.SteamPlayers(t.Context())

	require.NoError(t, err)
	assert.Contains(t, players, player)
	assert.NotContains(t, players, other)
}

// Games has no sign-in service in a program of its own.
func TestSteamJobSyncsThePlayers(t *testing.T) {
	seeds := testApp.TestSeeds()
	job := jobs.NewSteamJob(seeds.Services.Integrations, seeds.Services.Steam)
	assert.Equal(t, jobs.SteamJobID, job.ID())
	assert.NotZero(t, job.RunEvery())
	const player = "job-synced-player"
	require.NoError(t, testApp.SaveIntegrations(
		t.Context(), player, games.Integrations{SteamUserID: "76561197960287930"},
	))

	require.NoError(t, job.Run(t.Context(), logging.NewNopLogger()))

	synced, err := seeds.Services.Steam.GetAllGames(t.Context(), player)
	require.NoError(t, err)
	assert.NotEmpty(t, synced)
}
