package games_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/games"
	"tools.xdoubleu.com/apps/games/pkg/steam"
	gamesv1 "tools.xdoubleu.com/gen/games/v1"
	gamesv1connect "tools.xdoubleu.com/gen/games/v1/gamesv1connect"
	"tools.xdoubleu.com/internal/kit/testhelper"
)

func newGamesTestClient(t *testing.T) gamesv1connect.GamesServiceClient {
	t.Helper()
	ts := httptest.NewServer(getRoutes())
	t.Cleanup(ts.Close)
	return gamesv1connect.NewGamesServiceClient(connect.NewClient(connecthttp.NewTransport(
		http.DefaultClient,
		ts.URL,
		connecthttp.WithReadMaxBytes(0),
		connecthttp.WithHTTPGet(),
	)))
}

func TestConnectGetSteam(t *testing.T) {
	client := newGamesTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := &gamesv1.GetSteamRequest{}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	resp, err := client.GetSteam(ctx, req)
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	if resp.Steam != nil {
		assert.GreaterOrEqual(t, int(resp.Steam.TotalBacklog), 0)
		assert.NotNil(t, resp.Steam.Distribution)
	}
}

func TestConnectGetSteamGame(t *testing.T) {
	client := newGamesTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := &gamesv1.GetSteamGameRequest{
		GameId: 570,
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	// Only checks the call doesn't panic; the mock may lack the game.
	_, _ = client.GetSteamGame(ctx, req)
}

func TestConnectGetSteamGame_WithSeededData(t *testing.T) {
	seedSteamData(t)

	client := newGamesTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := &gamesv1.GetSteamGameRequest{
		GameId: 1,
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	resp, err := client.GetSteamGame(ctx, req)
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Data)
	assert.NotNil(t, resp.Data.Game)
	assert.NotEmpty(t, resp.Data.Game.LastSyncedAt,
		"GetSteamGame should populate last_synced_at")
}

func TestConnectGetRecentlyActiveGames(t *testing.T) {
	seedSteamData(t)

	client := newGamesTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := &gamesv1.GetRecentlyActiveGamesRequest{}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	resp, err := client.GetRecentlyActiveGames(ctx, req)
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.NotEmpty(t, resp.Games)

	found := false
	for _, g := range resp.Games {
		if g.Id == 1 {
			found = true
			assert.NotEmpty(t, g.LastPlayedAt)
		}
	}
	assert.True(t, found, "seeded game should appear in recent activity")
}

func TestConnectGetSteamDistribution_ValidBucket(t *testing.T) {
	client := newGamesTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := &gamesv1.GetSteamDistributionRequest{
		Bucket: 0,
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	resp, err := client.GetSteamDistribution(ctx, req)
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	if resp.Data != nil {
		assert.Equal(t, "0–9%", resp.Data.Label)
	}
}

func TestConnectGetSteamDistribution_InvalidBucket(t *testing.T) {
	client := newGamesTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := &gamesv1.GetSteamDistributionRequest{
		Bucket: 99,
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	_, err := client.GetSteamDistribution(ctx, req)
	assert.Error(t, err)
	var connectErr *connect.Error
	assert.True(t, errors.As(err, &connectErr))
}

func TestConnectGetSteamGame_UnknownGameIsNotFound(t *testing.T) {
	client := newGamesTestClient(t)
	ctx, info := connect.NewClientContext(t.Context())
	info.RequestHeader().Set("Cookie", accessToken.String())

	_, err := client.GetSteamGame(ctx, &gamesv1.GetSteamGameRequest{GameId: 999999})
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

// TestConnectRefreshSteamGame_GameNotFound: an unknown game is NotFound
// without Steam configured.
func TestConnectRefreshSteamGame_GameNotFound(t *testing.T) {
	//nolint:exhaustruct //empty: Steam not configured
	require.NoError(t, testApp.SaveIntegrations(
		t.Context(), userID, games.Integrations{},
	))
	client := newGamesTestClient(t)
	ctx, info := connect.NewClientContext(t.Context())
	info.RequestHeader().Set("Cookie", accessToken.String())

	_, err := client.RefreshSteamGame(
		ctx,
		&gamesv1.RefreshSteamGameRequest{GameId: 999999},
	)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

// TestConnectRefreshSteamGame_UnknownGameSkipsSteam: with Steam configured, an
// unknown game is NotFound before Steam (which rejects unknown apps) is asked.
func TestConnectRefreshSteamGame_UnknownGameSkipsSteam(t *testing.T) {
	const unknownGame = 999999
	app := newSyncTestApp(t, "refresh-unknown-game-user", syncFakeClient{
		games:     []steam.Game{},
		playerAch: map[int][]steam.Achievement{},
		schemaErr: map[int]bool{unknownGame: true},
	})
	ts := httptest.NewServer(testhelper.BuildMux(app))
	t.Cleanup(ts.Close)
	client := gamesv1connect.NewGamesServiceClient(connect.NewClient(
		connecthttp.NewTransport(http.DefaultClient, ts.URL, connecthttp.WithHTTPGet()),
	))
	ctx, info := connect.NewClientContext(t.Context())
	info.RequestHeader().Set("Cookie", accessToken.String())

	_, err := client.RefreshSteamGame(
		ctx,
		&gamesv1.RefreshSteamGameRequest{GameId: unknownGame},
	)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestConnectRefreshSteamGame_WithSeededData(t *testing.T) {
	seedSteamData(t)

	client := newGamesTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := &gamesv1.RefreshSteamGameRequest{GameId: 1}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	resp, err := client.RefreshSteamGame(ctx, req)
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.NotNil(t, resp.Data)
	assert.NotNil(t, resp.Data.Game)
	assert.NotEmpty(t, resp.Data.Achievements)
	assert.NotEmpty(t, resp.Data.Game.LastSyncedAt,
		"RefreshSteamGame should populate last_synced_at")
}

func TestConnectGetWishlist(t *testing.T) {
	seedSteamData(t)

	client := newGamesTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	_, err := testDB.Exec(context.Background(), `
		INSERT INTO games.steam_wishlist (game_id, user_id, name, priority)
		VALUES (3, $1, 'Undated', 0)`, userID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testDB.Exec(context.Background(),
			`DELETE FROM games.steam_wishlist WHERE user_id = $1 AND game_id = 3`, userID)
	})

	resp, err := client.GetWishlist(ctx, &gamesv1.GetWishlistRequest{})
	require.NoError(t, err)
	require.Len(t, resp.Games, 2, "the mock client wishlists app 2")
	assert.EqualValues(t, 2, resp.Games[0].Id, "ranked before unranked")
	assert.Equal(t, "wished", resp.Games[0].Name)
	assert.NotEmpty(t, resp.Games[0].AddedAt)
	assert.EqualValues(t, 3, resp.Games[1].Id)
	assert.Empty(t, resp.Games[1].AddedAt)
}

func TestConnectIntegrationsRoundTrip(t *testing.T) {
	client := newGamesTestClient(t)
	ctx, info := connect.NewClientContext(t.Context())
	info.RequestHeader().Set("Cookie", accessToken.String())

	_, err := client.SaveIntegrations(ctx, &gamesv1.SaveIntegrationsRequest{
		Integrations: &gamesv1.Integrations{SteamUserId: "76561198000000001"},
	})
	require.NoError(t, err)

	resp, err := client.GetIntegrations(ctx, &gamesv1.GetIntegrationsRequest{})
	require.NoError(t, err)
	assert.Equal(t, "76561198000000001", resp.Integrations.SteamUserId)
}

func TestConnectGetSeries(t *testing.T) {
	seedSteamData(t)

	client := newGamesTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	_, err := testDB.Exec(context.Background(), `
		INSERT INTO games.wikidata_series
			(steam_app_id, wikidata_qid, series_qid, series_label, position)
		VALUES (1, 'Q100', 'Q200', 'Test Saga', '1')
		ON CONFLICT (steam_app_id) DO UPDATE SET
			series_qid = 'Q200', series_label = 'Test Saga', position = '1'`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testDB.Exec(context.Background(),
			`DELETE FROM games.wikidata_series WHERE steam_app_id = 1`)
	})

	resp, err := client.GetSeries(ctx, &gamesv1.GetSeriesRequest{})
	require.NoError(t, err)
	require.Len(t, resp.Series, 1)
	assert.Equal(t, "Test Saga", resp.Series[0].Name)
	require.Len(t, resp.Series[0].Games, 1)
	assert.EqualValues(t, 1, resp.Series[0].Games[0].Game.Id)
	assert.Equal(t, "1", resp.Series[0].Games[0].Position)
}

func TestConnectGetWikidataGaps(t *testing.T) {
	ctx := context.Background()
	_, err := testDB.Exec(ctx, `
		INSERT INTO games.steam_games (id, user_id, name) VALUES
			(987101, $1, 'A no item'), (987102, $1, 'B no series'),
			(987103, $1, 'C no position'), (987104, $1, 'D complete'),
			(987105, $1, 'E unsynced')
		ON CONFLICT DO NOTHING`, userID)
	require.NoError(t, err)
	_, err = testDB.Exec(ctx, `
		INSERT INTO games.wikidata_series
			(steam_app_id, wikidata_qid, series_qid, series_label, position)
		VALUES (987101, '', '', '', ''), (987102, 'Q2', '', '', ''),
			(987103, 'Q3', 'Q9', 'S', ''), (987104, 'Q4', 'Q9', 'S', '1')
		ON CONFLICT (steam_app_id) DO UPDATE SET
			wikidata_qid = EXCLUDED.wikidata_qid, series_qid = EXCLUDED.series_qid,
			series_label = EXCLUDED.series_label, position = EXCLUDED.position`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testDB.Exec(ctx,
			`DELETE FROM games.steam_games WHERE id BETWEEN 987101 AND 987105`)
		_, _ = testDB.Exec(ctx,
			`DELETE FROM games.wikidata_series WHERE steam_app_id BETWEEN 987101 AND 987105`)
	})

	client := newGamesTestClient(t)
	cctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	resp, err := client.GetWikidataGaps(cctx, &gamesv1.GetWikidataGapsRequest{})
	require.NoError(t, err)
	got := map[int32]string{}
	for _, g := range resp.Gaps {
		got[g.GameId] = g.Gap
	}
	assert.Equal(t, "no_item", got[987101])
	assert.Equal(t, "no_series", got[987102])
	assert.Equal(t, "no_position", got[987103])
	assert.NotContains(t, got, int32(987104))
	assert.NotContains(t, got, int32(987105))
}
