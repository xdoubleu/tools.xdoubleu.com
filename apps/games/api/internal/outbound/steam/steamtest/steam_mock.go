package steamtest

import (
	"context"
	"time"

	"tools.xdoubleu.com/apps/games/api/internal/services"
)

const (
	mockGameName = "test"
	// MockWishlistAppID is the one app the mock client wishlists.
	MockWishlistAppID = 2
)

type MockSteamClient struct {
}

func NewMockSteamClient() services.SteamClient {
	return MockSteamClient{}
}

func (client MockSteamClient) GetOwnedGames(
	_ context.Context,
	_ string,
) (*services.OwnedGamesResponse, error) {
	response := services.OwnedGamesResponse{
		Response: services.OwnedGamesResponseData{
			GameCount: 1,
			Games: []services.SteamGame{
				{
					AppID:                    1,
					Name:                     mockGameName,
					HasCommunityVisibleStats: true,
					PlaytimeForever:          0,
					RtimeLastPlayed:          time.Now().UTC().Unix(),
				},
			},
		},
	}
	return &response, nil
}

func (client MockSteamClient) GetPlayerAchievements(
	_ context.Context,
	steamID string,
	_ int,
) (*services.AchievementsResponse, error) {
	response := services.AchievementsResponse{
		PlayerStats: services.PlayerStats{
			Success:  true,
			SteamID:  steamID,
			GameName: mockGameName,
			Achievements: []services.SteamAchievement{
				{
					APIName:  "TEST",
					Achieved: 1,
					UnlockTime: int64(
						time.Now().
							UTC().
							Sub(time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)).
							Seconds(),
					),
					Name:        mockGameName,
					Description: "Hello, World!",
				},
			},
		},
	}
	return &response, nil
}

func (client MockSteamClient) GetSchemaForGame(
	_ context.Context,
	_ int,
) (*services.GetSchemaForGameResponse, error) {
	//nolint:exhaustruct //skip
	return &services.GetSchemaForGameResponse{}, nil
}

func (client MockSteamClient) GetGlobalAchievementPercentagesForApp(
	_ context.Context,
	_ int,
) (*services.GlobalAchievementPercentagesResponse, error) {
	//nolint:exhaustruct //anonymous inner struct initialised via field assignment
	resp := services.GlobalAchievementPercentagesResponse{}
	resp.AchievementPercentages.Achievements = []services.GlobalAchievementPercent{
		{Name: "TEST", Percent: "42.0"},
	}
	return &resp, nil
}

func (client MockSteamClient) GetWishlist(
	_ context.Context,
	_ string,
) (*services.WishlistResponse, error) {
	//nolint:exhaustruct //anonymous inner struct initialised via field assignment
	resp := services.WishlistResponse{}
	resp.Response.Items = []services.WishlistItem{
		{AppID: MockWishlistAppID, Priority: 1, DateAdded: time.Now().UTC().Unix()},
	}
	return &resp, nil
}

func (client MockSteamClient) GetStoreItems(
	_ context.Context,
	appIDs []int,
) ([]services.StoreApp, error) {
	apps := make([]services.StoreApp, len(appIDs))
	for i, id := range appIDs {
		apps[i] = services.StoreApp{
			AppID: id,
			Name:  "wished",
			Assets: services.StoreAssets{
				MainCapsule: "", SmallCapsule: "", Header: "",
			},
		}
	}
	return apps, nil
}

func (client MockSteamClient) GetArchivedAchievements(
	_ context.Context,
	_ int,
) (map[string]bool, error) {
	return map[string]bool{}, nil
}
