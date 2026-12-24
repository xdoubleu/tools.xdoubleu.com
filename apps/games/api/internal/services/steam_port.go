package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

type SteamClient interface {
	GetOwnedGames(ctx context.Context, steamID string) (*OwnedGamesResponse, error)
	GetPlayerAchievements(
		ctx context.Context,
		steamID string,
		appID int,
	) (*AchievementsResponse, error)
	GetSchemaForGame(ctx context.Context, appID int) (*GetSchemaForGameResponse, error)
	GetGlobalAchievementPercentagesForApp(
		ctx context.Context,
		appID int,
	) (*GlobalAchievementPercentagesResponse, error)
	// GetArchivedAchievements returns the API names of the achievements the
	// developer retired; Steam keeps them in the schema but no longer shows
	// or counts them.
	GetArchivedAchievements(ctx context.Context, appID int) (map[string]bool, error)
}

// SteamWishlistClient is the wishlist half of the Steam API; the real client
// implements it beside Client.
type SteamWishlistClient interface {
	// GetWishlist returns the user's wishlisted apps; a private wishlist
	// comes back empty.
	GetWishlist(ctx context.Context, steamID string) (*WishlistResponse, error)
	// GetStoreItems resolves app ids to their store names and image paths.
	GetStoreItems(ctx context.Context, appIDs []int) ([]StoreApp, error)
}

// SteamCatalog reads the public Steam store catalog; it needs no key.
type SteamCatalog interface {
	SearchStore(ctx context.Context, term string) ([]StoreItem, error)
	// ReviewCount returns how many reviews appID has, in every language.
	ReviewCount(ctx context.Context, appID int) (int, error)
}

type SteamGame struct {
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
	GameCount int         `json:"game_count"`
	Games     []SteamGame `json:"games"`
}

type SteamAchievement struct {
	APIName     string `json:"apiname"`
	Achieved    int    `json:"achieved"`
	UnlockTime  int64  `json:"unlocktime"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type PlayerStats struct {
	SteamID      string             `json:"steamID"`
	GameName     string             `json:"gameName"`
	Achievements []SteamAchievement `json:"achievements"`
	Success      bool               `json:"success"`
}

type AchievementsResponse struct {
	PlayerStats PlayerStats `json:"playerstats"`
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

type GlobalAchievementPercent struct {
	Name    string      `json:"name"`
	Percent json.Number `json:"percent"`
}

type GlobalAchievementPercentagesResponse struct {
	AchievementPercentages struct {
		Achievements []GlobalAchievementPercent `json:"achievements"`
	} `json:"achievementpercentages"`
}

// WishlistItem is one wishlisted app; DateAdded is Unix seconds.
type WishlistItem struct {
	AppID     int   `json:"appid"`
	Priority  int   `json:"priority"`
	DateAdded int64 `json:"date_added"`
}

type WishlistResponse struct {
	Response struct {
		Items []WishlistItem `json:"items"`
	} `json:"response"`
}

// StoreApp is an app resolved through the store browse API.
type StoreApp struct {
	AppID  int         `json:"appid"`
	Name   string      `json:"name"`
	Assets StoreAssets `json:"assets"`
}

// ImageURL is the app's capsule, hashed when the store reports a hash.
func (a StoreApp) ImageURL() string {
	if a.Assets.MainCapsule == "" {
		return CapsuleURL(a.AppID)
	}
	return fmt.Sprintf("%s%d/%s", capsuleBase, a.AppID, a.Assets.MainCapsule)
}

// SmallCapsuleURL is the app's 231x87 capsule, empty when the store omits it.
func (a StoreApp) SmallCapsuleURL() string {
	return assetURL(a.AppID, a.Assets.SmallCapsule)
}

// HeaderURL is the app's header image, empty when the store omits it.
func (a StoreApp) HeaderURL() string {
	return assetURL(a.AppID, a.Assets.Header)
}

// StoreAssets holds an app's image paths, relative to its asset directory.
// Steam hashes each asset separately, so each path carries its own hash.
type StoreAssets struct {
	// MainCapsule is "[<hash>/]capsule_616x353.jpg".
	MainCapsule string `json:"main_capsule"`
	// SmallCapsule is "[<hash>/]capsule_231x87.jpg".
	SmallCapsule string `json:"small_capsule"`
	// Header is "[<hash>/]header.jpg".
	Header string `json:"header"`
}

// StoreItem is a Steam store search hit.
type StoreItem struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	ImageURL string `json:"-"`
}

// ErrNoSteamData means Steam has nothing to give for the request: a private
// profile, or an app without stats, achievements or a listing.
var ErrNoSteamData = errors.New("steam: no data")

const capsuleBase = "https://shared.cloudflare.steamstatic.com/" +
	"store_item_assets/steam/apps/"

// CapsuleURL is the 616x353 store capsule image of appID. Older apps serve it
// at this unhashed path; newer ones only under a hash (see StoreApp.ImageURL).
func CapsuleURL(appID int) string {
	return fmt.Sprintf("%s%d/capsule_616x353.jpg", capsuleBase, appID)
}

func assetURL(appID int, asset string) string {
	if asset == "" {
		return ""
	}
	return fmt.Sprintf("%s%d/%s", capsuleBase, appID, asset)
}
