package http_test

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gameshttp "tools.xdoubleu.com/apps/games/api/inbound/http"
	"tools.xdoubleu.com/apps/games/api/internal/gamestest"
)

const game = "/library/1"

func TestLibrary(t *testing.T) {
	c := newClient(t)
	library := read[gameshttp.Library](c, "/library")
	owned := slices.Concat(
		library.NotStarted, library.InProgress, library.Completed,
	)
	require.Len(t, owned, 1)
	assert.Equal(t, 1, owned[0].ID)
	assert.InDelta(t, 100, owned[0].Completion, 0)
	assert.InDelta(t, 100, library.CurrentRate, 0)
	assert.InDelta(t, 100, library.RealRate, 0)
	require.Len(t, library.Distribution, 11)
	assert.Equal(t, gameshttp.Count{Label: "100%", Games: 1}, library.Distribution[10])

	coOp := read[gameshttp.Library](c, "/library?mode=co-op")
	assert.Equal(t, 0, coOp.Distribution[10].Games)
	assert.Equal(t, refused, c.status(http.MethodGet, "/library?mode=other", nil))
}

func TestGame(t *testing.T) {
	c := newClient(t)
	detail := read[gameshttp.GameDetail](c, game)
	assert.Equal(t, "test", detail.Name)
	require.Len(t, detail.Achievements, 1)
	assert.True(t, detail.Achievements[0].Achieved)
	require.NotNil(t, detail.Achievements[0].GlobalPercent)
	assert.InDelta(t, 42, *detail.Achievements[0].GlobalPercent, 0)

	assert.Equal(t, unknown, c.status(http.MethodGet, "/library/999", nil))
}

func TestChangeGame(t *testing.T) {
	c := newClient(t)
	for _, on := range []bool{true, false} {
		changed := want[gameshttp.GameDetail](
			c, ok, http.MethodPut, game+"/favourite", body{"favourite": on},
		)
		assert.Equal(t, on, changed.Favourite)
		changed = want[gameshttp.GameDetail](
			c, ok, http.MethodPut, game+"/co-op", body{"coOp": on},
		)
		assert.Equal(t, on, changed.CoOp)
	}

	const other = "/library/999"
	assert.Equal(t, unknown,
		c.status(http.MethodPut, other+"/favourite", body{"favourite": true}))
	assert.Equal(t, unknown,
		c.status(http.MethodPut, other+"/co-op", body{"coOp": true}))
	assert.Equal(t, unknown, c.status(http.MethodPost, other+"/refresh", nil))
}

func TestRefresh(t *testing.T) {
	c := newClient(t)
	one := want[gameshttp.GameDetail](c, ok, http.MethodPost, game+"/refresh", nil)
	assert.Equal(t, 1, one.ID)

	_, err := fixture.DB.Exec(t.Context(),
		"UPDATE games.steam_games SET last_synced_at = '2020-01-01' WHERE user_id = $1",
		gamestest.UserID)
	require.NoError(t, err)
	before := read[gameshttp.RefreshState](c, "/refresh")
	require.NotNil(t, before.LastSyncedAt)

	want[gameshttp.RefreshState](c, accepted, http.MethodPost, "/refresh", nil)
	assert.Eventually(t, func() bool {
		state := read[gameshttp.RefreshState](c, "/refresh")
		return !state.Running && state.LastSyncedAt.After(*before.LastSyncedAt)
	}, 5*time.Second, 10*time.Millisecond)
	assert.False(t, read[gameshttp.RefreshState](c, "/refresh").Failed)
}

func TestListsNextToTheLibrary(t *testing.T) {
	c := newClient(t)
	recent := read[[]gameshttp.RecentGame](c, "/recent")
	require.Len(t, recent, 1)
	assert.Equal(t, "test", recent[0].Name)

	wished := read[[]gameshttp.WishlistGame](c, "/wishlist")
	require.Len(t, wished, 1)
	assert.Equal(t, "wished", wished[0].Name)

	_, err := fixture.DB.Exec(t.Context(), `
		INSERT INTO games.wikidata_series
		    (steam_app_id, wikidata_qid, series_qid, series_label, position)
		VALUES (1, 'Q1', 'Q2', 'Tests', '3')
		ON CONFLICT DO NOTHING`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err = fixture.DB.Exec(context.Background(),
			"DELETE FROM games.wikidata_series WHERE steam_app_id = 1")
		require.NoError(t, err)
	})
	series := read[[]gameshttp.Series](c, "/series")
	require.Len(t, series, 1)
	assert.Equal(t, "Tests", series[0].Name)
	require.Len(t, series[0].Games, 1)
	assert.Equal(t, "3", series[0].Games[0].Position)
}

func TestDistribution(t *testing.T) {
	c := newClient(t)
	complete := read[gameshttp.Range](c, "/distribution/10")
	assert.Equal(t, "100%", complete.Label)
	assert.Len(t, complete.Games, 1)
	assert.Empty(t, read[gameshttp.Range](c, "/distribution/10?mode=co-op").Games)

	assert.Equal(t, unknown, c.status(http.MethodGet, "/distribution/11", nil))
	assert.Equal(t, refused,
		c.status(http.MethodGet, "/distribution/1?mode=other", nil))
}

func TestProgress(t *testing.T) {
	c := newClient(t)
	today := time.Now().UTC().Format(time.DateOnly)
	rates := read[[]gameshttp.Rate](c, "/progress?from="+today+"&to="+today)
	assert.Equal(t, []gameshttp.Rate{{Day: today, Rate: 100}}, rates)

	// A period that ends before it starts has no days.
	assert.Empty(t, read[[]gameshttp.Rate](
		c, "/progress?from=2100-02-01&to=2100-01-01",
	))
	assert.Equal(t, refused, c.status(http.MethodGet, "/progress", nil))
	assert.Equal(t, refused,
		c.status(http.MethodGet, "/progress?from=yesterday&to="+today, nil))
}

func TestSettings(t *testing.T) {
	c := newClient(t)
	const path = "/settings"
	assert.Equal(t, gone,
		c.status(http.MethodPut, path, body{"steamUserId": "123"}))
	assert.Equal(t, "123", read[gameshttp.Settings](c, path).SteamUserID)
	for _, id := range []string{"me", "123456789012345678901"} {
		assert.Equal(t, refused,
			c.status(http.MethodPut, path, body{"steamUserId": id}), id)
	}
	assert.Equal(t, gone, c.status(http.MethodPut, path, body{"steamUserId": ""}))
	assert.Empty(t, read[gameshttp.Settings](c, path).SteamUserID)
}
