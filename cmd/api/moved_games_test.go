package main

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	games "tools.xdoubleu.com/apps/games/api"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/identity/pocketid"
	pocketidadapters "tools.xdoubleu.com/platform/api/identity/pocketid/adapters"
)

// movedGamesOn is what the old server has of Games, with Games' own database.
func movedGamesOn(t *testing.T) movedGames {
	t.Helper()
	_, name := serviceDBNames(t)
	_, err := testApp.db.Exec(t.Context(), "CREATE DATABASE "+name)
	require.NoError(t, err)
	own := serviceDBPool(t, "", name)
	cfg := testApp.config
	cfg.GamesDBDsn = serviceDBURL(t, "", name)
	logger := logging.NewNopLogger()
	require.NoError(t, games.New(t.Context(), nil, logger, cfg, own).
		ApplyMigrations(t.Context(), own))
	moved := newMovedGames(t.Context(), testApp.auth, logger, cfg, testApp.db)
	t.Cleanup(func() { _ = moved.Shutdown(t.Context()) })
	return moved
}

// Taste and the tools read what someone has in Games' own database, where people go
// by their Pocket ID account.
func TestMovedGamesReadsTheOwnDatabase(t *testing.T) {
	moved := movedGamesOn(t)
	links, subject := pocketidadapters.NewLinks(testApp.db), uuid.NewString()

	played, err := moved.ListConsumption(t.Context(), testUserID)
	require.NoError(t, err, "without a Pocket ID account there is nothing to read")
	assert.Empty(t, played)
	backlog, err := moved.ListBacklog(t.Context(), testUserID)
	require.NoError(t, err)
	assert.Empty(t, backlog)

	require.NoError(t, links.Link(t.Context(), testUserID,
		pocketid.Identity{Subject: subject, Username: "gamer"}))
	t.Cleanup(func() { _ = links.Unlink(t.Context(), testUserID) })
	pool, err := newDBPool(logging.NewNopLogger(), moved.games.Config.GamesDBDsn, 1)
	require.NoError(t, err)
	defer pool.Close()
	_, err = pool.Exec(t.Context(), `
		INSERT INTO games.steam_games (id, user_id, name, is_delisted,
			completion_rate, contribution, playtime_forever, last_played)
		VALUES (1, $1, 'Played', false, '50.00', '0', 600, now()),
			(2, $1, 'Unplayed', false, '', '0', 0, NULL)`, subject)
	require.NoError(t, err)

	played, err = moved.ListConsumption(t.Context(), testUserID)
	require.NoError(t, err)
	assert.NotEmpty(t, played)
	backlog, err = moved.ListBacklog(t.Context(), testUserID)
	require.NoError(t, err)
	assert.NotEmpty(t, backlog)
}

func TestMovedGamesFailsWithoutAnAnswer(t *testing.T) {
	moved := movedGamesOn(t)
	broken, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := moved.ListConsumption(broken, testUserID)
	require.Error(t, err)
	_, err = moved.ListBacklog(broken, testUserID)
	require.Error(t, err)
	_, err = moved.FindGame(broken, testUserID, "Portal")
	require.Error(t, err)
}

// Its own program runs the jobs: here they would write what someone changed there.
func TestMovedAppStartsAndMigratesNothing(t *testing.T) {
	moved := movedGamesOn(t)
	require.NoError(t, moved.Start())
	require.NoError(t, moved.ApplyMigrations(t.Context(), nil))
	assert.Equal(t, "games", moved.GetName())
}
