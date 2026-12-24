package games_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/internal/domain/consumption"
)

func TestListBacklog(t *testing.T) {
	ctx := context.Background()
	const uid = "games-backlog-test-user"
	_, err := testDB.Exec(ctx, "DELETE FROM games.steam_games WHERE user_id = $1", uid)
	require.NoError(t, err)
	_, err = testDB.Exec(
		ctx,
		"DELETE FROM games.steam_wishlist WHERE user_id = $1",
		uid,
	)
	require.NoError(t, err)
	_, err = testDB.Exec(ctx, `
		INSERT INTO games.steam_games (id, user_id, name, playtime_forever)
		VALUES (1, $1, 'Unplayed', 0), (2, $1, 'Played', 600)`, uid)
	require.NoError(t, err)
	_, err = testDB.Exec(ctx, `
		INSERT INTO games.steam_wishlist (game_id, user_id, name, priority)
		VALUES (3, $1, 'Wanted', 1)`, uid)
	require.NoError(t, err)

	items, err := testApp.ListBacklog(ctx, uid)
	require.NoError(t, err)

	require.Len(t, items, 2)
	assert.Equal(t, "Unplayed", items[0].Title)
	assert.Equal(t, consumption.DomainGames, items[0].Domain)
	assert.Equal(t, "games", items[0].App)
	assert.Equal(t, "Wanted", items[1].Title)
}

func TestListBacklog_Error(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := testApp.ListBacklog(ctx, "backlog-error-user")
	assert.Error(t, err)
}
