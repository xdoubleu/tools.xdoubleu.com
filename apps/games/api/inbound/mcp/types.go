package mcp

import (
	"time"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
)

// Game is one game in the user's library or wishlist.
type Game struct {
	ID                  int    `json:"id"`
	Name                string `json:"name"`
	IsDelisted          bool   `json:"is_delisted"`
	InCompletionAverage bool   `json:"in_completion_average"`
	CompletionRate      string `json:"completion_rate"`
	Contribution        string `json:"contribution"`
	Playtime            int    `json:"playtime"`
	ImageURL            string `json:"image_url"`
	SmallCapsuleURL     string `json:"small_capsule_url,omitempty"`
	HeaderURL           string `json:"header_url,omitempty"`
	LastSyncedAt        string `json:"last_synced_at"`
	Favourite           bool   `json:"favourite"`
	CoOp                bool   `json:"co_op"`
}

// Achievement is one achievement of a game.
type Achievement struct {
	Name          string   `json:"name"`
	DisplayName   string   `json:"display_name"`
	Description   string   `json:"description"`
	IconURL       string   `json:"icon_url"`
	Achieved      bool     `json:"achieved"`
	GlobalPercent *float64 `json:"global_percent,omitempty"`
}

// SteamResponse is a user's library overview.
type SteamResponse struct {
	NotStarted   []Game   `json:"not_started"`
	InProgress   []Game   `json:"in_progress"`
	Completed    []Game   `json:"completed"`
	TotalBacklog int      `json:"total_backlog"`
	CurrentRate  string   `json:"current_rate"`
	Distribution []int    `json:"distribution"`
	Labels       []string `json:"labels"`
	Values       []string `json:"values"`
	DateStart    string   `json:"date_start"`
	DateEnd      string   `json:"date_end"`
	Delisted     []Game   `json:"delisted"`
	RealRate     string   `json:"real_rate"`
}

// SteamGameResponse is one game with its achievements.
type SteamGameResponse struct {
	Game         Game          `json:"game"`
	Achievements []Achievement `json:"achievements"`
}

// SteamDistributionResponse is the games in one completion-rate bucket.
type SteamDistributionResponse struct {
	Label string `json:"label"`
	Games []Game `json:"games"`
}

// RecentGame is a game played lately.
type RecentGame struct {
	ID              int    `json:"id"`
	Name            string `json:"name"`
	CompletionRate  string `json:"completion_rate"`
	ImageURL        string `json:"image_url"`
	SmallCapsuleURL string `json:"small_capsule_url,omitempty"`
	HeaderURL       string `json:"header_url,omitempty"`
	LastPlayedAt    string `json:"last_played_at"`
	Playtime        int    `json:"playtime"`
}

// Integrations holds the user's external-account settings for Games.
type Integrations struct {
	SteamUserID string `json:"steam_user_id"`
}

// WishlistGame is a game on the user's Steam wishlist.
type WishlistGame struct {
	ID              int    `json:"id"`
	Name            string `json:"name"`
	ImageURL        string `json:"image_url"`
	Priority        int    `json:"priority"`
	AddedAt         string `json:"added_at,omitempty"`
	SmallCapsuleURL string `json:"small_capsule_url,omitempty"`
	HeaderURL       string `json:"header_url,omitempty"`
}

// SeriesGame is an owned game in a Wikidata series.
type SeriesGame struct {
	Game     Game   `json:"game"`
	Position string `json:"position,omitempty"`
	Played   bool   `json:"played"`
}

// Series groups the user's owned games by the series they belong to.
type Series struct {
	QID            string       `json:"qid"`
	Name           string       `json:"name"`
	Games          []SeriesGame `json:"games"`
	PlayedCount    int          `json:"played_count"`
	CompletedCount int          `json:"completed_count"`
	CompletionRate string       `json:"completion_rate"`
}

// WikidataGap is a library game missing Wikidata data.
type WikidataGap struct {
	GameID      int    `json:"game_id"`
	Name        string `json:"name"`
	WikidataQID string `json:"wikidata_qid,omitempty"`
	SeriesQID   string `json:"series_qid,omitempty"`
	SeriesLabel string `json:"series_label,omitempty"`
	Gap         string `json:"gap"`
}

type GetSteamResponse struct {
	Steam SteamResponse `json:"steam"`
}

type GetSteamGameResponse struct {
	Data SteamGameResponse `json:"data"`
}

type GetSteamDistributionResponse struct {
	Data SteamDistributionResponse `json:"data"`
}

type GetRecentlyActiveGamesResponse struct {
	Games []RecentGame `json:"games"`
}

type GetWishlistResponse struct {
	Games []WishlistGame `json:"games"`
}

type GetSeriesResponse struct {
	Series []Series `json:"series"`
}

type GetWikidataGapsResponse struct {
	Gaps []WikidataGap `json:"gaps"`
}

type GetIntegrationsResponse struct {
	Integrations Integrations `json:"integrations"`
}

func gameFrom(g domain.Game) Game {
	return Game{
		ID:                  g.ID,
		Name:                g.Name,
		IsDelisted:          g.IsDelisted,
		InCompletionAverage: g.InCompletionAverage,
		CompletionRate:      g.CompletionRate,
		Contribution:        g.Contribution,
		Playtime:            g.Playtime,
		ImageURL:            g.ImageURL,
		SmallCapsuleURL:     g.SmallCapsuleURL,
		HeaderURL:           g.HeaderURL,
		LastSyncedAt:        g.LastSyncedAt.Format(time.RFC3339),
		Favourite:           g.Favourite,
		CoOp:                g.CoOp,
	}
}

func gamesFrom(games []domain.Game) []Game {
	result := make([]Game, len(games))
	for i, g := range games {
		result[i] = gameFrom(g)
	}
	return result
}

func achievementsFrom(achievements []domain.Achievement) []Achievement {
	result := make([]Achievement, len(achievements))
	for i, a := range achievements {
		result[i] = Achievement{
			Name:          a.Name,
			DisplayName:   a.DisplayName,
			Description:   a.Description,
			IconURL:       a.IconURL,
			Achieved:      a.Achieved,
			GlobalPercent: a.GlobalPercent,
		}
	}
	return result
}

func steamFrom(o *domain.SteamOverview) SteamResponse {
	distribution := make([]int, len(o.Distribution))
	copy(distribution, o.Distribution)
	labels := o.Labels
	if labels == nil {
		labels = []string{}
	}
	values := o.Values
	if values == nil {
		values = []string{}
	}
	return SteamResponse{
		NotStarted:   gamesFrom(o.NotStarted),
		InProgress:   gamesFrom(o.InProgress),
		Completed:    gamesFrom(o.Completed),
		TotalBacklog: o.TotalBacklog,
		CurrentRate:  o.CurrentRate,
		Distribution: distribution,
		Labels:       labels,
		Values:       values,
		DateStart:    o.DateStart.Format(domain.ProgressDateFormat),
		DateEnd:      o.DateEnd.Format(domain.ProgressDateFormat),
		Delisted:     gamesFrom(o.Delisted),
		RealRate:     o.RealRate,
	}
}

func steamGameFrom(d *domain.SteamGameDetail) SteamGameResponse {
	return SteamGameResponse{
		Game:         gameFrom(d.Game),
		Achievements: achievementsFrom(d.Achievements),
	}
}

func recentGamesFrom(games []domain.RecentGame) []RecentGame {
	result := make([]RecentGame, len(games))
	for i, g := range games {
		result[i] = RecentGame{
			ID:              g.ID,
			Name:            g.Name,
			CompletionRate:  g.CompletionRate,
			ImageURL:        g.ImageURL,
			SmallCapsuleURL: g.SmallCapsuleURL,
			HeaderURL:       g.HeaderURL,
			LastPlayedAt:    g.LastPlayed.Format(domain.ProgressDateFormat),
			Playtime:        g.Playtime,
		}
	}
	return result
}

func wishlistFrom(items []domain.WishlistItem) []WishlistGame {
	games := make([]WishlistGame, len(items))
	for i, it := range items {
		addedAt := ""
		if it.AddedAt != nil {
			addedAt = it.AddedAt.Format(time.RFC3339)
		}
		games[i] = WishlistGame{
			ID:              it.ID,
			Name:            it.Name,
			ImageURL:        it.ImageURL,
			SmallCapsuleURL: it.SmallCapsuleURL,
			HeaderURL:       it.HeaderURL,
			Priority:        it.Priority,
			AddedAt:         addedAt,
		}
	}
	return games
}

func seriesFrom(series []domain.Series) []Series {
	result := make([]Series, len(series))
	for i, s := range series {
		games := make([]SeriesGame, len(s.Games))
		for j, g := range s.Games {
			games[j] = SeriesGame{
				Game:     gameFrom(g.Game),
				Position: g.Position,
				Played:   g.Playtime > 0,
			}
		}
		result[i] = Series{
			QID:            s.QID,
			Name:           s.Name,
			Games:          games,
			PlayedCount:    s.PlayedCount,
			CompletedCount: s.CompletedCount,
			CompletionRate: s.CompletionRate,
		}
	}
	return result
}

func wikidataGapsFrom(gaps []domain.WikidataGap) []WikidataGap {
	result := make([]WikidataGap, len(gaps))
	for i, g := range gaps {
		result[i] = WikidataGap{
			GameID:      g.GameID,
			Name:        g.Name,
			WikidataQID: g.QID,
			SeriesQID:   g.SeriesQID,
			SeriesLabel: g.SeriesLabel,
			Gap:         g.Gap,
		}
	}
	return result
}

// dateRange parses an optional window, defaulting to the last year.
func dateRange(dateStart, dateEnd string) (time.Time, time.Time) {
	end := time.Now()
	start := end.AddDate(-1, 0, 0)

	if dateStart != "" {
		if t, err := time.Parse(domain.ProgressDateFormat, dateStart); err == nil {
			start = t
		}
	}
	if dateEnd != "" {
		if t, err := time.Parse(domain.ProgressDateFormat, dateEnd); err == nil {
			end = t
		}
	}
	return start, end
}
