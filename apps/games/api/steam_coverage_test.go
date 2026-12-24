package games_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	games "tools.xdoubleu.com/apps/games/api"
	"tools.xdoubleu.com/apps/games/api/internal/domain"
	"tools.xdoubleu.com/apps/games/api/internal/services"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
)

// seedSteamData imports steam games for userID via the mock client.
func seedSteamData(t *testing.T) {
	t.Helper()
	ctx := context.Background()

	err := testApp.SaveIntegrations(
		ctx,
		userID,
		games.Integrations{
			SteamUserID: "76561197960287930",
		},
	)
	require.NoError(t, err)

	err = testApp.TestSeeds().Services.Steam.SyncUser(ctx, userID)
	require.NoError(t, err)
}

// mockEmptyAchievementsSteamClient returns no player achievements, so the
// schema defines the set.
type mockEmptyAchievementsSteamClient struct{}

func (mockEmptyAchievementsSteamClient) GetOwnedGames(
	_ context.Context,
	_ string,
) (*services.OwnedGamesResponse, error) {
	return &services.OwnedGamesResponse{
		Response: services.OwnedGamesResponseData{
			GameCount: 1,
			Games: []services.SteamGame{
				{ //nolint:exhaustruct //only required fields
					AppID:                    9999,
					Name:                     "no-achievements game",
					HasCommunityVisibleStats: true,
				},
			},
		},
	}, nil
}

func (mockEmptyAchievementsSteamClient) GetPlayerAchievements(
	_ context.Context,
	steamID string,
	_ int,
) (*services.AchievementsResponse, error) {
	return &services.AchievementsResponse{
		PlayerStats: services.PlayerStats{
			Success:      true,
			SteamID:      steamID,
			GameName:     "no-achievements game",
			Achievements: []services.SteamAchievement{},
		},
	}, nil
}

func (mockEmptyAchievementsSteamClient) GetSchemaForGame(
	_ context.Context,
	_ int,
) (*services.GetSchemaForGameResponse, error) {
	return &services.GetSchemaForGameResponse{
		Game: services.GameSchema{ //nolint:exhaustruct //only required fields
			AvailableGameStats: services.AvailableGameStats{
				Achievements: []services.AchievementSchema{
					{ //nolint:exhaustruct //only required fields
						Name:        "SCHEMA_ACH",
						DisplayName: "Schema Achievement",
					},
				},
			},
		},
	}, nil
}

func (mockEmptyAchievementsSteamClient) GetGlobalAchievementPercentagesForApp(
	_ context.Context,
	_ int,
) (*services.GlobalAchievementPercentagesResponse, error) {
	//nolint:exhaustruct //anonymous inner struct via field assignment
	resp := services.GlobalAchievementPercentagesResponse{}
	resp.AchievementPercentages.Achievements = []services.GlobalAchievementPercent{}
	return &resp, nil
}

// TestSteamCompletionRate_NotFound: no record yields "0.00".
func TestSteamCompletionRate_NotFound(t *testing.T) {
	const isolatedUser = "steam-rate-notfound-user"
	rate, err := testApp.TestSeeds().Services.Progress.GetCurrentSteamCompletionRate(
		context.Background(), isolatedUser,
	)
	require.NoError(t, err)
	assert.Equal(t, "0.00", rate)
}

// TestSteamCompletionRate_WithRecord: a saved rate is read back.
func TestSteamCompletionRate_WithRecord(t *testing.T) {
	ctx := context.Background()
	const isolatedUser = "steam-rate-record-user"
	today := time.Now().UTC().Format(domain.ProgressDateFormat)

	err := testApp.TestSeeds().Services.Progress.Save(
		ctx, isolatedUser, []string{today}, []string{"55.00"},
	)
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = testDB.Exec(ctx,
			`DELETE FROM games.progress WHERE user_id = $1`,
			isolatedUser,
		)
	})

	rate, err := testApp.TestSeeds().Services.Progress.GetCurrentSteamCompletionRate(
		ctx, isolatedUser,
	)
	require.NoError(t, err)
	assert.Equal(t, "55.00", rate)
}

// TestGetRecentlyActiveGames_Repo: played games are returned by last_played;
// never-played games are excluded.
func TestGetRecentlyActiveGames_Repo(t *testing.T) {
	seedSteamData(t)
	ctx := context.Background()

	games, err := testApp.TestSeeds().Repositories.Steam.GetRecentlyActiveGames(
		ctx, userID, 10,
	)
	require.NoError(t, err)

	var found *domain.RecentGame
	for i := range games {
		if games[i].ID == 1 {
			found = &games[i]
		}
	}
	require.NotNil(t, found, "seeded game should be recently active")
	assert.False(t, found.LastPlayed.IsZero())

	// A game with unlocks but no last_played drops out.
	_, err = testDB.Exec(
		ctx,
		"UPDATE games.steam_games SET last_played = NULL WHERE id = $1 AND user_id = $2",
		1,
		userID,
	)
	require.NoError(t, err)

	afterClear, err := testApp.TestSeeds().Repositories.Steam.GetRecentlyActiveGames(
		ctx, userID, 10,
	)
	require.NoError(t, err)
	for _, g := range afterClear {
		assert.NotEqual(t, 1, g.ID, "game with no last_played should be excluded")
	}
}

// TestGetAveragedGames_FiltersByMode: the co-op filter narrows the averaged
// set the distribution and headline rate read.
func TestGetAveragedGames_FiltersByMode(t *testing.T) {
	ctx := context.Background()
	const isolatedUser = "averaged-mode-filter-user"

	t.Cleanup(func() {
		_, _ = testDB.Exec(ctx,
			`DELETE FROM games.steam_games WHERE user_id = $1`, isolatedUser)
	})

	_, err := testDB.Exec(ctx, `
		INSERT INTO games.steam_games (id, user_id, name, completion_rate,
		                               in_completion_average, co_op)
		VALUES (1, $1, 'solo', '50.00', true, false),
		       (2, $1, 'co-op', '50.00', true, true),
		       (3, $1, 'outside average', '50.00', false, true)`, isolatedUser)
	require.NoError(t, err)

	repo := testApp.TestSeeds().Repositories.Steam

	all, err := repo.GetAveragedGames(ctx, isolatedUser, domain.PlayModeAll)
	require.NoError(t, err)
	assert.Len(t, all, 2, "all keeps every averaged game regardless of co_op")

	solo, err := repo.GetAveragedGames(ctx, isolatedUser, domain.PlayModeSolo)
	require.NoError(t, err)
	require.Len(t, solo, 1)
	assert.Equal(t, 1, solo[0].ID)

	coOp, err := repo.GetAveragedGames(ctx, isolatedUser, domain.PlayModeCoOp)
	require.NoError(t, err)
	require.Len(t, coOp, 1)
	assert.Equal(t, 2, coOp[0].ID)
}

// TestGetRecentlyActive_Service covers the service wrapper.
func TestGetRecentlyActive_Service(t *testing.T) {
	seedSteamData(t)

	games, err := testApp.TestSeeds().Services.Steam.GetRecentlyActive(
		context.Background(), userID,
	)
	require.NoError(t, err)

	found := false
	for _, g := range games {
		if g.ID == 1 {
			found = true
		}
	}
	assert.True(t, found, "seeded game should be returned by the service")
}

// TestUpsertGames_SetsLastSyncedAt: last_synced_at is written and read back.
func TestUpsertGames_SetsLastSyncedAt(t *testing.T) {
	ctx := context.Background()
	const isolatedUser = "last-synced-at-test-user"

	game := &domain.Game{ //nolint:exhaustruct //defaults are fine for test
		ID:             88881,
		Name:           "sync-ts test game",
		IsDelisted:     false,
		CompletionRate: "0.00",
		Contribution:   "0.0000",
		Playtime:       0,
		ImageURL:       "",
	}

	err := testApp.TestSeeds().Repositories.Steam.UpsertGames(
		ctx,
		nil,
		map[int]*domain.Game{
			game.ID: game,
		},
		isolatedUser,
	)
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = testDB.Exec(ctx,
			`DELETE FROM games.steam_games WHERE user_id = $1`,
			isolatedUser,
		)
	})

	got, err := testApp.TestSeeds().Repositories.Steam.GetGameByID(
		ctx,
		game.ID,
		isolatedUser,
	)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.False(t, got.LastSyncedAt.IsZero(),
		"UpsertGames should set last_synced_at to a non-zero timestamp")
}

// TestSyncUser_SchemaOnlyAchievements covers the schema-only path.
func TestSyncUser_SchemaOnlyAchievements(t *testing.T) {
	ctx := context.Background()
	const isolatedUserID = "upsert-schema-test-user-id"

	app2 := games.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(isolatedUserID),
		testApp.Logger,
		testCfg,
		testDB,
		func(_ string) services.SteamClient {
			return mockEmptyAchievementsSteamClient{}
		},
	)

	err := app2.SaveIntegrations(
		ctx,
		isolatedUserID,
		games.Integrations{
			SteamUserID: "76561197960287930",
		},
	)
	require.NoError(t, err)

	err = app2.TestSeeds().Services.Steam.SyncUser(ctx, isolatedUserID)
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = testDB.Exec(ctx,
			`DELETE FROM games.steam_games WHERE user_id = $1`,
			isolatedUserID,
		)
		_, _ = testDB.Exec(ctx,
			`DELETE FROM games.integrations WHERE user_id = $1`,
			isolatedUserID,
		)
	})
}

func (mockEmptyAchievementsSteamClient) GetArchivedAchievements(
	_ context.Context,
	_ int,
) (map[string]bool, error) {
	return map[string]bool{}, nil
}

// TestGetRealCompletionRate_CountsNotStarted: a not-started game with
// achievements pulls the real rate down; one without achievements is ignored.
func TestGetRealCompletionRate_CountsNotStarted(t *testing.T) {
	ctx := context.Background()
	const isolatedUser = "real-rate-test-user"

	t.Cleanup(func() {
		_, _ = testDB.Exec(ctx,
			`DELETE FROM games.steam_achievements WHERE user_id = $1`, isolatedUser)
		_, _ = testDB.Exec(ctx,
			`DELETE FROM games.steam_games WHERE user_id = $1`, isolatedUser)
	})

	_, err := testDB.Exec(ctx, `
		INSERT INTO games.steam_games (id, user_id, name, completion_rate,
		                               in_completion_average)
		VALUES (1, $1, 'done', '100.00', true),
		       (2, $1, 'not started', '0.00', true),
		       (3, $1, 'no achievements', '0.00', true),
		       (4, $1, 'delisted', '0.00', false)`, isolatedUser)
	require.NoError(t, err)
	_, err = testDB.Exec(ctx, `
		INSERT INTO games.steam_achievements (name, user_id, game_id, achieved)
		VALUES ('a', $1, 1, true), ('a', $1, 2, false), ('a', $1, 4, false)`,
		isolatedUser)
	require.NoError(t, err)

	rate, err := testApp.TestSeeds().Services.Steam.GetRealCompletionRate(
		ctx, isolatedUser,
	)
	require.NoError(t, err)
	assert.Equal(t, "50.00", rate)
}
