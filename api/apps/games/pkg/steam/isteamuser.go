package steam

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type Achievement struct {
	APIName     string `json:"apiname"`
	Achieved    int    `json:"achieved"`
	UnlockTime  int64  `json:"unlocktime"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type Game struct {
	AppID                    int    `json:"appid"`
	Name                     string `json:"name"`
	HasCommunityVisibleStats bool   `json:"has_community_visible_stats"`
	PlaytimeForever          int    `json:"playtime_forever"`
	// RtimeLastPlayed is the last session's Unix time, 0 if never played.
	RtimeLastPlayed int64 `json:"rtime_last_played"`
}

type OwnedGamesResponse struct {
	Response OwnedGamesResponseData `json:"response"`
}

type OwnedGamesResponseData struct {
	GameCount int    `json:"game_count"`
	Games     []Game `json:"games"`
}

func (client client) GetOwnedGames(
	ctx context.Context,
	steamID string,
) (*OwnedGamesResponse, error) {
	var ownedGamesResponse OwnedGamesResponse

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

type AchievementsResponse struct {
	PlayerStats PlayerStats `json:"playerstats"`
}

type PlayerStats struct {
	SteamID      string        `json:"steamID"`
	GameName     string        `json:"gameName"`
	Achievements []Achievement `json:"achievements"`
	Success      bool          `json:"success"`
}

func (client client) GetPlayerAchievements(
	ctx context.Context,
	steamID string,
	appID int,
) (*AchievementsResponse, error) {
	var achievementsResponse AchievementsResponse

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

type GetSchemaForGameResponse struct {
	Game GameSchema `json:"game"`
}

type GameSchema struct {
	GameName           string             `json:"gameName"`
	GameVersion        string             `json:"gameVersion"`
	AvailableGameStats AvailableGameStats `json:"availableGameStats"`
}

type AvailableGameStats struct {
	Achievements []AchievementSchema `json:"achievements"`
}

type AchievementSchema struct {
	Name         string `json:"name"`
	DefaultValue int    `json:"defaultValue"`
	DisplayName  string `json:"displayName"`
	Description  string `json:"description"`
	Hidden       int    `json:"hidden"`
	Icon         string `json:"icon"`
	IconGray     string `json:"icongray"`
}

func (client client) GetSchemaForGame(
	ctx context.Context,
	appID int,
) (*GetSchemaForGameResponse, error) {
	var getSchemaForGameResponse GetSchemaForGameResponse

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

type GlobalAchievementPercent struct {
	Name    string      `json:"name"`
	Percent json.Number `json:"percent"`
}

type GlobalAchievementPercentagesResponse struct {
	AchievementPercentages struct {
		Achievements []GlobalAchievementPercent `json:"achievements"`
	} `json:"achievementpercentages"`
}

func (client client) GetGlobalAchievementPercentagesForApp(
	ctx context.Context,
	appID int,
) (*GlobalAchievementPercentagesResponse, error) {
	var resp GlobalAchievementPercentagesResponse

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
