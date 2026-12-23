package steam

import (
	"context"
	"fmt"
	"strings"

	"tools.xdoubleu.com/apps/games/api/internal/services"
)

func (client client) GetOwnedGames(
	ctx context.Context,
	steamID string,
) (*services.OwnedGamesResponse, error) {
	var ownedGamesResponse services.OwnedGamesResponse

	//nolint:lll //it is what it is
	err := client.sendRequestAPI(
		ctx,
		"IPlayerService/GetOwnedGames/v0001",
		fmt.Sprintf(
			`steamid=%s&include_appinfo=true&include_played_free_games=true&include_free_sub=true`,
			steamID,
		),
		&ownedGamesResponse,
	)
	if err != nil {
		return nil, err
	}

	return &ownedGamesResponse, nil
}

func (client client) GetPlayerAchievements(
	ctx context.Context,
	steamID string,
	appID int,
) (*services.AchievementsResponse, error) {
	var achievementsResponse services.AchievementsResponse

	err := client.sendRequestAPI(
		ctx,
		"ISteamUserStats/GetPlayerAchievements/v0001",
		fmt.Sprintf("steamid=%s&appid=%d", steamID, appID),
		&achievementsResponse,
	)
	if err != nil {
		return nil, noDataOr(err)
	}

	return &achievementsResponse, nil
}

func (client client) GetSchemaForGame(
	ctx context.Context,
	appID int,
) (*services.GetSchemaForGameResponse, error) {
	var getSchemaForGameResponse services.GetSchemaForGameResponse

	err := client.sendRequestAPI(
		ctx,
		"ISteamUserStats/GetSchemaForGame/v2",
		fmt.Sprintf("appid=%d", appID),
		&getSchemaForGameResponse,
	)
	if err != nil {
		return nil, noDataOr(err)
	}

	achievements := getSchemaForGameResponse.Game.AvailableGameStats.Achievements
	for i := range achievements {
		achievements[i].Icon = rewriteIconURL(achievements[i].Icon)
		achievements[i].IconGray = rewriteIconURL(achievements[i].IconGray)
	}

	return &getSchemaForGameResponse, nil
}

const (
	legacyIconPrefix = "https://steamcdn-a.akamaihd.net/" +
		"steamcommunity/public/images/apps/"
	iconPrefix = "https://shared.fastly.steamstatic.com/" +
		"community_assets/images/apps/"
)

// rewriteIconURL moves an achievement icon off the legacy CDN path, which
// still serves only older icons.
func rewriteIconURL(url string) string {
	if rest, ok := strings.CutPrefix(url, legacyIconPrefix); ok {
		return iconPrefix + rest
	}
	return url
}

func (client client) GetGlobalAchievementPercentagesForApp(
	ctx context.Context,
	appID int,
) (*services.GlobalAchievementPercentagesResponse, error) {
	var resp services.GlobalAchievementPercentagesResponse

	err := client.sendRequestAPI(
		ctx,
		"ISteamUserStats/GetGlobalAchievementPercentagesForApp/v0002",
		fmt.Sprintf("gameid=%d", appID),
		&resp,
	)
	if err != nil {
		return nil, noDataOr(err)
	}

	return &resp, nil
}

type gameAchievementsResponse struct {
	Response struct {
		Achievements []struct {
			InternalName string `json:"internal_name"`
			Archived     bool   `json:"archived"`
		} `json:"achievements"`
	} `json:"response"`
}

func (client client) GetArchivedAchievements(
	ctx context.Context,
	appID int,
) (map[string]bool, error) {
	var resp gameAchievementsResponse

	err := client.sendRequestAPI(
		ctx,
		"IPlayerService/GetGameAchievements/v1",
		fmt.Sprintf("appid=%d&language=english", appID),
		&resp,
	)
	if err != nil {
		return nil, noDataOr(err)
	}

	archived := map[string]bool{}
	for _, a := range resp.Response.Achievements {
		if a.Archived {
			archived[a.InternalName] = true
		}
	}

	return archived, nil
}
