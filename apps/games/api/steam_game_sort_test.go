package games_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	games "tools.xdoubleu.com/apps/games/api"
	"tools.xdoubleu.com/apps/games/api/internal/gamestest"
	"tools.xdoubleu.com/apps/games/api/internal/services"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
)

// twoAchievementsMock returns two achievements, only one with a global
// percent, to hit the sort comparator's nil branches.
type twoAchievementsMock struct{}

// fourAchievementsMock returns four achievements for game 9, two with and two
// without a global percent, covering every sort comparator branch.
type fourAchievementsMock struct{}

// TestGetSteamGame_SortBranches covers GetSteamGame's nil-percent
// sort branches.
func TestGetSteamGame_SortBranches(t *testing.T) {
	const isolatedUser = "sort-branch-test-user"

	app2 := games.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(isolatedUser),
		testApp.Logger,
		testCfg,
		testDB,
		func(_ string) services.SteamClient {
			return twoAchievementsMock{}
		},
		gamestest.SteamAccounts{Names: nil, Err: nil},
	)

	err := app2.TestSeeds().Services.Steam.SyncUser(context.Background(), isolatedUser)
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = testDB.Exec(context.Background(),
			`DELETE FROM games.steam_games WHERE user_id = $1`, isolatedUser)
		_, _ = testDB.Exec(context.Background(),
			`DELETE FROM games.integrations WHERE user_id = $1`, isolatedUser)
	})

	detail, err := app2.TestSeeds().Services.Library.GetSteamGame(
		context.Background(), isolatedUser, 7,
	)
	require.NoError(t, err)
	assert.Len(t, detail.Achievements, 2)
}

// TestSyncGame_SortBranches covers SyncGame's nil-percent sort branches and
// happy path.
func TestSyncGame_SortBranches(t *testing.T) {
	const isolatedUser = "refresh-sort-branch-user"

	app2 := games.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(isolatedUser),
		testApp.Logger,
		testCfg,
		testDB,
		func(_ string) services.SteamClient { return twoAchievementsMock{} },
		gamestest.SteamAccounts{Names: nil, Err: nil},
	)
	require.NoError(
		t,
		app2.TestSeeds().Services.Steam.SyncUser(context.Background(), isolatedUser),
	)

	t.Cleanup(func() {
		_, _ = testDB.Exec(context.Background(),
			`DELETE FROM games.steam_achievements WHERE user_id = $1`, isolatedUser)
		_, _ = testDB.Exec(context.Background(),
			`DELETE FROM games.steam_games WHERE user_id = $1`, isolatedUser)
		_, _ = testDB.Exec(context.Background(),
			`DELETE FROM games.user_integrations WHERE user_id = $1`, isolatedUser)
	})

	svc := app2.TestSeeds().Services
	require.NoError(t, svc.Steam.SyncGame(context.Background(), isolatedUser, 7))
	detail, err := svc.Library.GetSteamGame(context.Background(), isolatedUser, 7)
	require.NoError(t, err)
	assert.Len(t, detail.Achievements, 2)
}

// TestSyncGame_AllSortBranches covers the remaining sort comparator branches.
func TestSyncGame_AllSortBranches(t *testing.T) {
	const isolatedUser = "refresh-all-sort-user"
	ctx := context.Background()

	app2 := games.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(isolatedUser),
		testApp.Logger,
		testCfg,
		testDB,
		func(_ string) services.SteamClient { return fourAchievementsMock{} },
		gamestest.SteamAccounts{Names: nil, Err: nil},
	)
	require.NoError(t, app2.TestSeeds().Services.Steam.SyncUser(ctx, isolatedUser))

	t.Cleanup(func() {
		_, _ = testDB.Exec(ctx,
			`DELETE FROM games.steam_achievements WHERE user_id = $1`, isolatedUser)
		_, _ = testDB.Exec(ctx,
			`DELETE FROM games.steam_games WHERE user_id = $1`, isolatedUser)
		_, _ = testDB.Exec(ctx,
			`DELETE FROM games.user_integrations WHERE user_id = $1`, isolatedUser)
	})

	svc := app2.TestSeeds().Services
	require.NoError(t, svc.Steam.SyncGame(ctx, isolatedUser, 9))
	detail, err := svc.Library.GetSteamGame(ctx, isolatedUser, 9)
	require.NoError(t, err)
	assert.Len(t, detail.Achievements, 4,
		"all four achievements should be returned after refresh")
}

// TestSyncGame_SyncError: a SyncGame failure returns the fetch error.
func TestSyncGame_SyncError(t *testing.T) {
	const isolatedUser = "refresh-sync-error-user"
	const gameID = 7

	// schemaErr makes SyncGame fail; SyncUser still stores the game.
	app2 := newSyncTestApp(t, isolatedUser, syncFakeClient{
		games: []services.SteamGame{{ //nolint:exhaustruct //only required fields
			AppID: gameID, Name: "Sync Error Game", HasCommunityVisibleStats: true,
		}},
		playerAch: map[int][]services.SteamAchievement{},
		schemaErr: map[int]bool{gameID: true},
	})
	require.NoError(
		t,
		app2.TestSeeds().Services.Steam.SyncUser(t.Context(), isolatedUser),
	)

	err := app2.TestSeeds().Services.Steam.SyncGame(t.Context(), isolatedUser, gameID)
	require.ErrorContains(t, err, "schema unavailable")
}

func (twoAchievementsMock) GetOwnedGames(
	_ context.Context,
	_ string,
) (*services.OwnedGamesResponse, error) {
	return &services.OwnedGamesResponse{
		Response: services.OwnedGamesResponseData{
			GameCount: 1,
			Games: []services.SteamGame{
				{ //nolint:exhaustruct //only required fields
					AppID:                    7,
					Name:                     "two-ach game",
					HasCommunityVisibleStats: true,
				},
			},
		},
	}, nil
}

func (fourAchievementsMock) GetOwnedGames(
	_ context.Context,
	_ string,
) (*services.OwnedGamesResponse, error) {
	return &services.OwnedGamesResponse{
		Response: services.OwnedGamesResponseData{
			GameCount: 1,
			Games: []services.SteamGame{
				{ //nolint:exhaustruct //only required fields
					AppID:                    9,
					Name:                     "four-ach game",
					HasCommunityVisibleStats: true,
				},
			},
		},
	}, nil
}

func (twoAchievementsMock) GetPlayerAchievements(
	_ context.Context,
	steamID string,
	_ int,
) (*services.AchievementsResponse, error) {
	return &services.AchievementsResponse{
		PlayerStats: services.PlayerStats{
			Success:  true,
			SteamID:  steamID,
			GameName: "two-ach game",
			Achievements: []services.SteamAchievement{
				{
					APIName:     "ACH_A",
					Achieved:    1,
					UnlockTime:  0,
					Name:        "Alpha",
					Description: "",
				},
				{
					APIName:     "ACH_B",
					Achieved:    0,
					UnlockTime:  0,
					Name:        "Beta",
					Description: "",
				},
			},
		},
	}, nil
}

func (fourAchievementsMock) GetPlayerAchievements(
	_ context.Context,
	steamID string,
	_ int,
) (*services.AchievementsResponse, error) {
	return &services.AchievementsResponse{
		PlayerStats: services.PlayerStats{
			Success:  true,
			SteamID:  steamID,
			GameName: "four-ach game",
			Achievements: []services.SteamAchievement{
				// Two with global percents (different values → exercises *pi > *pj)
				{
					APIName:     "ACH_HIGH",
					Achieved:    0,
					UnlockTime:  0,
					Name:        "",
					Description: "",
				},
				{
					APIName:     "ACH_LOW",
					Achieved:    0,
					UnlockTime:  0,
					Name:        "",
					Description: "",
				},
				// Two without global percents (exercises both-nil DisplayName branch)
				{
					APIName:     "ACH_NIL_A",
					Achieved:    0,
					UnlockTime:  0,
					Name:        "",
					Description: "",
				},
				{
					APIName:     "ACH_NIL_B",
					Achieved:    0,
					UnlockTime:  0,
					Name:        "",
					Description: "",
				},
			},
		},
	}, nil
}

func (twoAchievementsMock) GetSchemaForGame(
	_ context.Context,
	_ int,
) (*services.GetSchemaForGameResponse, error) {
	//nolint:exhaustruct //skip
	return &services.GetSchemaForGameResponse{}, nil
}

func (fourAchievementsMock) GetSchemaForGame(
	_ context.Context,
	_ int,
) (*services.GetSchemaForGameResponse, error) {
	//nolint:exhaustruct //empty schema; DisplayNames default to ""
	return &services.GetSchemaForGameResponse{}, nil
}

func (twoAchievementsMock) GetGlobalAchievementPercentagesForApp(
	_ context.Context,
	_ int,
) (*services.GlobalAchievementPercentagesResponse, error) {
	// Only ACH_A has a global percent.
	//nolint:exhaustruct //anonymous inner struct initialised via field assignment
	resp := services.GlobalAchievementPercentagesResponse{}
	resp.AchievementPercentages.Achievements = []services.GlobalAchievementPercent{
		{Name: "ACH_A", Percent: "75.0"},
	}
	return &resp, nil
}

func (fourAchievementsMock) GetGlobalAchievementPercentagesForApp(
	_ context.Context,
	_ int,
) (*services.GlobalAchievementPercentagesResponse, error) {
	//nolint:exhaustruct //anonymous inner struct initialised via field assignment
	resp := services.GlobalAchievementPercentagesResponse{}
	resp.AchievementPercentages.Achievements = []services.GlobalAchievementPercent{
		{Name: "ACH_HIGH", Percent: "90.0"},
		{Name: "ACH_LOW", Percent: "10.0"},
		// ACH_NIL_A and ACH_NIL_B intentionally omitted → nil GlobalPercent
	}
	return &resp, nil
}

func (twoAchievementsMock) GetArchivedAchievements(
	_ context.Context,
	_ int,
) (map[string]bool, error) {
	return map[string]bool{}, nil
}

func (fourAchievementsMock) GetArchivedAchievements(
	_ context.Context,
	_ int,
) (map[string]bool, error) {
	return map[string]bool{}, nil
}
