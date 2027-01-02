//nolint:exhaustruct // sparse MCP test arguments
package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gamesmcp "tools.xdoubleu.com/apps/games/api/inbound/mcp"
	"tools.xdoubleu.com/apps/games/api/internal/gamestest"
	"tools.xdoubleu.com/common/api/access"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/mcptools"
)

//nolint:gochecknoglobals //needed for tests
var fixture gamestest.Fixture

const userID = gamestest.UserID

func TestMain(m *testing.M) {
	fixture = gamestest.Setup()
	os.Exit(m.Run())
}

// mcpSession serves the app's tools as the test user, holding the games app.
func mcpSession(t *testing.T) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	fixture.SeedSteamData(t)

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	fixture.App.ToolsFor(func(_ context.Context, id string) (string, error) {
		return id, nil
	}).RegisterMCPTools(mcptools.NewTools(srv, access.Of("games")))
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			//nolint:exhaustruct // only the ID and app grant matter here
			user := shareddomain.User{
				ID: userID, Role: shareddomain.RoleUser,
				AppAccess: []string{"games"}, Groups: []string{"games"},
			}
			return next(context.WithValue(ctx, constants.UserContextKey, user), method, req)
		}
	})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := srv.Connect(ctx, serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = serverSession.Close() })
	c := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil)
	session, err := c.Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func callToolText(
	t *testing.T,
	s *mcp.ClientSession,
	name string,
	args map[string]any,
) (string, error) {
	t.Helper()
	res, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err, name)
	text, ok := res.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	if res.IsError {
		return "", errors.New(text.Text)
	}
	return text.Text, nil
}

func callTool(
	t *testing.T,
	s *mcp.ClientSession,
	name string,
	args map[string]any,
	out any,
) error {
	t.Helper()
	text, err := callToolText(t, s, name, args)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(text), out)
}

//nolint:funlen // one flow covers every Steam tool
func TestMCPSteamTools(t *testing.T) {
	s := mcpSession(t)

	raw, err := callToolText(t, s, "games_get_steam", map[string]any{})
	require.NoError(t, err)
	assert.Contains(t, raw, `"not_started":[]`)
	assert.Contains(t, raw, `"in_progress":[]`)
	assert.Contains(t, raw, `"total_backlog":0`)
	var steam gamesmcp.GetSteamResponse
	require.NoError(t, json.Unmarshal([]byte(raw), &steam))
	var seeded *gamesmcp.Game
	for i := range steam.Steam.Completed {
		if steam.Steam.Completed[i].ID == 1 {
			seeded = &steam.Steam.Completed[i]
		}
	}
	require.NotNil(t, seeded)
	assert.Equal(t, "test", seeded.Name)
	assert.Equal(t, "100.00", seeded.CompletionRate)
	assert.Equal(t, "100.00", steam.Steam.CurrentRate)
	assert.Equal(t, "100.00", steam.Steam.RealRate)
	assert.Len(t, steam.Steam.Distribution, 11)
	assert.Positive(t, steam.Steam.Distribution[10])

	var filtered gamesmcp.GetSteamResponse
	require.NoError(t, callTool(t, s, "games_get_steam",
		map[string]any{"mode": "co-op"}, &filtered))

	var game gamesmcp.GetSteamGameResponse
	require.NoError(t, callTool(t, s, "games_get_steam_game",
		map[string]any{"game_id": 1}, &game))
	assert.Equal(t, 1, game.Data.Game.ID)
	assert.NotEmpty(t, game.Data.Game.LastSyncedAt)
	assert.True(t, game.Data.Game.InCompletionAverage)
	require.Len(t, game.Data.Achievements, 1)
	assert.Equal(t, "TEST", game.Data.Achievements[0].Name)
	assert.True(t, game.Data.Achievements[0].Achieved)
	require.NotNil(t, game.Data.Achievements[0].GlobalPercent)
	assert.InDelta(t, 42, *game.Data.Achievements[0].GlobalPercent, 0)

	var complete gamesmcp.GetSteamDistributionResponse
	require.NoError(t, callTool(t, s, "games_get_steam_distribution",
		map[string]any{"bucket": 10}, &complete))
	assert.Equal(t, "100%", complete.Data.Label)
	require.Len(t, complete.Data.Games, 1)

	emptyRaw, err := callToolText(t, s, "games_get_steam_distribution",
		map[string]any{"bucket": 0, "mode": "co-op"})
	require.NoError(t, err)
	assert.Contains(t, emptyRaw, `"games":[]`)

	var recent gamesmcp.GetRecentlyActiveGamesResponse
	require.NoError(t, callTool(t, s, "games_get_recently_active_games",
		map[string]any{}, &recent))
	var recentSeeded *gamesmcp.RecentGame
	for i := range recent.Games {
		if recent.Games[i].ID == 1 {
			recentSeeded = &recent.Games[i]
		}
	}
	require.NotNil(t, recentSeeded)
	assert.NotEmpty(t, recentSeeded.LastPlayedAt)

	var wishlist gamesmcp.GetWishlistResponse
	require.NoError(t, callTool(t, s, "games_get_wishlist",
		map[string]any{}, &wishlist))
	require.Len(t, wishlist.Games, 1)
	assert.Equal(t, 2, wishlist.Games[0].ID)
	assert.Equal(t, "wished", wishlist.Games[0].Name)
	assert.Equal(t, 1, wishlist.Games[0].Priority)
	assert.NotEmpty(t, wishlist.Games[0].AddedAt)

	var integrations gamesmcp.GetIntegrationsResponse
	require.NoError(t, callTool(t, s, "games_get_integrations",
		map[string]any{}, &integrations))
	assert.Equal(t, gamestest.SteamID, integrations.Integrations.SteamUserID)

	seriesRaw, err := callToolText(t, s, "games_get_series", map[string]any{})
	require.NoError(t, err)
	assert.Contains(t, seriesRaw, `"series":`)
	gapsRaw, err := callToolText(t, s, "games_get_wikidata_gaps", map[string]any{})
	require.NoError(t, err)
	assert.Contains(t, gapsRaw, `"gaps":`)
}

func TestMCPSeriesAndWikidataGaps(t *testing.T) {
	s := mcpSession(t)
	ctx := t.Context()

	_, err := fixture.DB.Exec(ctx, `
		INSERT INTO games.wikidata_series
			(steam_app_id, wikidata_qid, series_qid, series_label, position)
		VALUES (1, 'Q100', 'Q200', 'Test Saga', '1')
		ON CONFLICT (steam_app_id) DO UPDATE SET
			series_qid = 'Q200', series_label = 'Test Saga', position = '1'`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = fixture.DB.Exec(context.Background(),
			`DELETE FROM games.wikidata_series WHERE steam_app_id = 1`)
	})

	var series gamesmcp.GetSeriesResponse
	require.NoError(t, callTool(t, s, "games_get_series", map[string]any{}, &series))
	var saga *gamesmcp.Series
	for i := range series.Series {
		if series.Series[i].Name == "Test Saga" {
			saga = &series.Series[i]
		}
	}
	require.NotNil(t, saga)
	require.Len(t, saga.Games, 1)
	assert.Equal(t, 1, saga.Games[0].Game.ID)
	assert.Equal(t, "1", saga.Games[0].Position)

	_, err = fixture.DB.Exec(ctx, `
		INSERT INTO games.steam_games (id, user_id, name) VALUES
			(987101, $1, 'A no item'), (987102, $1, 'B no series'),
			(987103, $1, 'C no position'), (987104, $1, 'D complete'),
			(987105, $1, 'E unsynced')
		ON CONFLICT DO NOTHING`, userID)
	require.NoError(t, err)
	_, err = fixture.DB.Exec(ctx, `
		INSERT INTO games.wikidata_series
			(steam_app_id, wikidata_qid, series_qid, series_label, position)
		VALUES (987101, '', '', '', ''), (987102, 'Q2', '', '', ''),
			(987103, 'Q3', 'Q9', 'S', ''), (987104, 'Q4', 'Q9', 'S', '1')
		ON CONFLICT (steam_app_id) DO UPDATE SET
			wikidata_qid = EXCLUDED.wikidata_qid, series_qid = EXCLUDED.series_qid,
			series_label = EXCLUDED.series_label, position = EXCLUDED.position`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = fixture.DB.Exec(ctx,
			`DELETE FROM games.steam_games WHERE id BETWEEN 987101 AND 987105`)
		_, _ = fixture.DB.Exec(
			ctx,
			`DELETE FROM games.wikidata_series WHERE steam_app_id BETWEEN 987101 AND 987105`,
		)
	})

	var gaps gamesmcp.GetWikidataGapsResponse
	require.NoError(t, callTool(t, s, "games_get_wikidata_gaps",
		map[string]any{}, &gaps))
	got := map[int]string{}
	for _, g := range gaps.Gaps {
		got[g.GameID] = g.Gap
	}
	assert.Equal(t, "no_item", got[987101])
	assert.Equal(t, "no_series", got[987102])
	assert.Equal(t, "no_position", got[987103])
	assert.NotContains(t, got, 987104)
	assert.NotContains(t, got, 987105)
}

func TestMCPToolErrors(t *testing.T) {
	s := mcpSession(t)

	var out gamesmcp.GetSteamDistributionResponse
	require.ErrorContains(t, callTool(t, s, "games_get_steam_distribution",
		map[string]any{"bucket": 99}, &out), "invalid bucket")
	require.ErrorContains(t, callTool(t, s, "games_get_steam_distribution",
		map[string]any{"bucket": 0, "mode": "bogus"}, &out), "invalid play mode")

	var steam gamesmcp.GetSteamResponse
	require.ErrorContains(t, callTool(t, s, "games_get_steam",
		map[string]any{"mode": "bogus"}, &steam), "invalid play mode")

	var game gamesmcp.GetSteamGameResponse
	require.Error(t, callTool(t, s, "games_get_steam_game",
		map[string]any{"game_id": 999999}, &game))
}
