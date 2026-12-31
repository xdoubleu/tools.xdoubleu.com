package games_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
	gamesdb "tools.xdoubleu.com/apps/games/api/internal/outbound/postgres"
)

func TestWikidataRepository(t *testing.T) {
	ctx := t.Context()
	repo := gamesdb.New(testDB).Wikidata

	_, err := testDB.Exec(
		ctx, `DELETE FROM games.wikidata_series
		WHERE steam_app_id IN (987001, 987004, 987005)`,
	)
	require.NoError(t, err)

	require.NoError(t, repo.Upsert(ctx, nil, time.Now()))

	_, ok, err := repo.Get(ctx, 987001)
	require.NoError(t, err)
	assert.False(t, ok)

	row := domain.WikidataSeries{
		SteamAppID: 987001, QID: "Q1", SeriesQID: "Q9", SeriesLabel: "S", Position: "1",
	}
	require.NoError(t, repo.Upsert(ctx, []domain.WikidataSeries{row}, time.Now()))
	got, ok, err := repo.Get(ctx, 987001)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, row, got)

	row.Position = "2"
	require.NoError(t, repo.Upsert(ctx, []domain.WikidataSeries{row}, time.Now()))
	got, _, err = repo.Get(ctx, 987001)
	require.NoError(t, err)
	assert.Equal(t, "2", got.Position)

	// A batch keeps every row's fields paired with its own app id.
	batch := []domain.WikidataSeries{
		{
			SteamAppID: 987004, QID: "Q2", SeriesQID: "Q8",
			SeriesLabel: "T", Position: "2",
		},
		{
			SteamAppID: 987005, QID: "Q3", SeriesQID: "Q7",
			SeriesLabel: "U", Position: "3",
		},
	}
	require.NoError(t, repo.Upsert(ctx, batch, time.Now()))
	for _, want := range batch {
		got, ok, err = repo.Get(ctx, want.SteamAppID)
		require.NoError(t, err)
		assert.True(t, ok)
		assert.Equal(t, want, got)
	}

	_, err = testDB.Exec(ctx, `
		INSERT INTO games.steam_games (id, user_id, name) VALUES (987002, $1, 'g')
		ON CONFLICT DO NOTHING`, userID)
	require.NoError(t, err)
	_, err = testDB.Exec(ctx, `
		INSERT INTO games.steam_wishlist (game_id, user_id, name) VALUES (987003, $1, 'w')
		ON CONFLICT DO NOTHING`, userID)
	require.NoError(t, err)
	ids, err := repo.SteamAppIDs(ctx)
	require.NoError(t, err)
	assert.Contains(t, ids, 987002)
	assert.Contains(t, ids, 987003)
}
