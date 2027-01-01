package games_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	games "tools.xdoubleu.com/apps/games/api"
	"tools.xdoubleu.com/apps/games/api/internal/domain"
	"tools.xdoubleu.com/apps/games/api/internal/gamestest"
	"tools.xdoubleu.com/apps/games/api/internal/services"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
)

// zeroAchievementsSteamClient returns one unachieved achievement, landing the
// game in GetBacklog.
type zeroAchievementsSteamClient struct{}

func (zeroAchievementsSteamClient) GetOwnedGames(
	_ context.Context,
	_ string,
) (*services.OwnedGamesResponse, error) {
	return &services.OwnedGamesResponse{
		Response: services.OwnedGamesResponseData{
			GameCount: 1,
			Games: []services.SteamGame{
				{ //nolint:exhaustruct //only required fields
					AppID:                    8001,
					Name:                     "zero-completion game",
					HasCommunityVisibleStats: true,
				},
			},
		},
	}, nil
}

func (zeroAchievementsSteamClient) GetPlayerAchievements(
	_ context.Context,
	steamID string,
	_ int,
) (*services.AchievementsResponse, error) {
	return &services.AchievementsResponse{
		PlayerStats: services.PlayerStats{
			Success:  true,
			SteamID:  steamID,
			GameName: "zero-completion game",
			Achievements: []services.SteamAchievement{
				{
					APIName:     "ZERO_ACH",
					Achieved:    0,
					UnlockTime:  0,
					Name:        "Unearned",
					Description: "",
				},
			},
		},
	}, nil
}

func (zeroAchievementsSteamClient) GetSchemaForGame(
	_ context.Context,
	_ int,
) (*services.GetSchemaForGameResponse, error) {
	//nolint:exhaustruct //skip
	return &services.GetSchemaForGameResponse{}, nil
}

func (zeroAchievementsSteamClient) GetGlobalAchievementPercentagesForApp(
	_ context.Context,
	_ int,
) (*services.GlobalAchievementPercentagesResponse, error) {
	//nolint:exhaustruct //anonymous inner struct via field assignment
	resp := services.GlobalAchievementPercentagesResponse{}
	resp.AchievementPercentages.Achievements = []services.GlobalAchievementPercent{
		{Name: "ZERO_ACH", Percent: "50.0"},
	}
	return &resp, nil
}

// TestGetSteam_WithBacklogAndInProgress seeds a 0% user (backlog) and
// a 50% user (in progress).
func TestGetSteam_WithBacklogAndInProgress(t *testing.T) {
	ctx := context.Background()

	const backlogUser = "steam-getbacklog-coverage-user"
	const inProgressUser = "steam-getinprogress-coverage-user"

	setupSteamUser := func(
		isolatedUser string,
		factory func(string) services.SteamClient,
	) *games.Games {
		app2 := games.NewInner(
			context.Background(),
			sharedmocks.NewMockedAuthService(isolatedUser),
			testApp.Logger,
			testCfg,
			testDB,
			factory,
			gamestest.SteamAccounts{Names: nil, Err: nil},
		)
		err := app2.TestSeeds().Services.Steam.SyncUser(ctx, isolatedUser)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = testDB.Exec(context.Background(),
				`DELETE FROM games.steam_games WHERE user_id = $1`, isolatedUser)
			_, _ = testDB.Exec(
				context.Background(),
				`DELETE FROM games.user_integrations WHERE user_id = $1`,
				isolatedUser,
			)
		})
		return app2
	}

	backlogApp := setupSteamUser(backlogUser, func(_ string) services.SteamClient {
		return zeroAchievementsSteamClient{}
	})
	inProgressApp := setupSteamUser(
		inProgressUser,
		func(_ string) services.SteamClient {
			return twoAchievementsMock{}
		},
	)
	end := time.Now()
	start := end.AddDate(-1, 0, 0)

	for _, tc := range []struct {
		app  *games.Games
		user string
	}{
		{backlogApp, backlogUser},
		{inProgressApp, inProgressUser},
	} {
		overview, err := tc.app.TestSeeds().Services.Library.GetSteam(
			ctx, tc.user, start, end, domain.PlayModeAll,
		)
		require.NoError(t, err)
		assert.NotNil(t, overview)
	}
}

func (zeroAchievementsSteamClient) GetArchivedAchievements(
	_ context.Context,
	_ int,
) (map[string]bool, error) {
	return map[string]bool{}, nil
}
