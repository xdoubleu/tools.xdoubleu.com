package games_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	games "tools.xdoubleu.com/apps/games/api"
	"tools.xdoubleu.com/apps/games/api/inbound/jobs"
	"tools.xdoubleu.com/apps/games/api/internal/gamestest"
	"tools.xdoubleu.com/apps/games/api/internal/services"
	"tools.xdoubleu.com/kit/api/logging"
)

type namedPlayers []string

func (p namedPlayers) SteamPlayers(context.Context) ([]string, error) {
	return p, nil
}

func TestSteamPlayersComeFromConnections(t *testing.T) {
	const player, other = "job-player", "job-no-steam"
	app := games.NewInner(
		t.Context(),
		testApp.SignIn(),
		testApp.Logger,
		testCfg,
		testDB,
		func(string) services.SteamClient { return nil },
		gamestest.SteamAccounts{
			IDs:   map[string]string{player: "123456", other: ""},
			Names: []string{player},
		},
	)

	players, err := app.TestSeeds().Services.Accounts.SteamPlayers(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []string{player}, players)
}

// Games has no sign-in service in a program of its own.
func TestSteamJobSyncsThePlayers(t *testing.T) {
	seeds := testApp.TestSeeds()
	const player = "job-synced-player"
	job := jobs.NewSteamJob(namedPlayers{player}, seeds.Services.Steam)
	assert.Equal(t, jobs.SteamJobID, job.ID())
	assert.NotZero(t, job.RunEvery())

	require.NoError(t, job.Run(t.Context(), logging.NewNopLogger()))

	synced, err := seeds.Services.Steam.GetAllGames(t.Context(), player)
	require.NoError(t, err)
	assert.NotEmpty(t, synced)
}
