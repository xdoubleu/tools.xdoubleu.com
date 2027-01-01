package http

import (
	"math"
	"strconv"
	"time"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
	"tools.xdoubleu.com/apps/games/api/internal/services"
)

// Art is where the store has pictures of a game; empty when it has none.
type Art struct {
	ImageURL        string `json:"imageUrl"`
	SmallCapsuleURL string `json:"smallCapsuleUrl"`
	HeaderURL       string `json:"headerUrl"`
}

// Game is a game someone owns. Times played are in minutes, completion is the
// percentage of its achievements.
type Game struct {
	Art

	ID         int     `json:"id"`
	Name       string  `json:"name"`
	Playtime   int     `json:"playtime"`
	Completion float64 `json:"completion"`
	Favourite  bool    `json:"favourite"`
	CoOp       bool    `json:"coOp"`
	// No longer in the library on Steam.
	Delisted     bool      `json:"delisted"`
	LastSyncedAt time.Time `json:"lastSyncedAt"`
}

// Achievement is one achievement of a game.
type Achievement struct {
	Name string `json:"name"`
	// Empty for a hidden one.
	Description string `json:"description"`
	IconURL     string `json:"iconUrl"`
	Achieved    bool   `json:"achieved"`
	// How many of all players have it, as a percentage, if Steam tells.
	GlobalPercent *float64 `json:"globalPercent,omitempty"`
}

// GameDetail is a game with its achievements, the most common first.
type GameDetail struct {
	Game

	Achievements []Achievement `json:"achievements" nullable:"false"`
}

// Library is everything someone owns, with the figures about it.
type Library struct {
	NotStarted []Game `json:"notStarted" nullable:"false"`
	InProgress []Game `json:"inProgress" nullable:"false"`
	Completed  []Game `json:"completed"  nullable:"false"`
	// The average completion of started games, whatever the play mode.
	CurrentRate float64 `json:"currentRate"`
	// The average completion of all games, whatever the play mode.
	RealRate     float64 `json:"realRate"`
	Distribution []Count `json:"distribution" nullable:"false"`
}

// Count is how many games are complete for a percentage in this range.
type Count struct {
	Label string `json:"label"`
	Games int    `json:"games"`
}

// Range is the games complete for a percentage in one range.
type Range struct {
	Label string `json:"label"`
	Games []Game `json:"games" nullable:"false"`
}

// Rate is the average completion on a day.
type Rate struct {
	Day  string  `json:"day"  format:"date"`
	Rate float64 `json:"rate"`
}

// RecentGame is a game played lately.
type RecentGame struct {
	Art

	ID           int       `json:"id"`
	Name         string    `json:"name"`
	Playtime     int       `json:"playtime"`
	Completion   float64   `json:"completion"`
	LastPlayedAt time.Time `json:"lastPlayedAt"`
}

// WishlistGame is a game on someone's Steam wishlist.
type WishlistGame struct {
	Art

	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Series is the games someone owns of one series, in order.
type Series struct {
	ID         string       `json:"id"`
	Name       string       `json:"name"`
	Games      []SeriesGame `json:"games"      nullable:"false"`
	Played     int          `json:"played"`
	Completed  int          `json:"completed"`
	Completion float64      `json:"completion"`
}

// SeriesGame is a game at its place in a series.
type SeriesGame struct {
	ID         int     `json:"id"`
	Name       string  `json:"name"`
	Completion float64 `json:"completion"`
	Played     bool    `json:"played"`
	// Such as "2"; empty when unknown.
	Position string `json:"position"`
}

// RefreshState is how fresh a library is.
type RefreshState struct {
	Running bool `json:"running"`
	// The last refresh since the server started went wrong.
	Failed bool `json:"failed"`
	// How many games the refresh has read, of how many there are.
	Processed int `json:"processed"`
	Total     int `json:"total"`
	// Left out when it never was.
	LastSyncedAt *time.Time `json:"lastSyncedAt,omitempty"`
}

// Settings is whether a Steam library is connected.
type Settings struct {
	Connected bool `json:"connected"`
}

// percent reads a stored percentage, such as "66.50". One that can't be told
// is stored as something else, and counts as nothing.
func percent(stored string) float64 {
	value, err := strconv.ParseFloat(stored, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	return value
}

func gameFrom(g domain.Game) Game {
	return Game{
		Art:          Art{g.ImageURL, g.SmallCapsuleURL, g.HeaderURL},
		ID:           g.ID,
		Name:         g.Name,
		Playtime:     g.Playtime,
		Completion:   percent(g.CompletionRate),
		Favourite:    g.Favourite,
		CoOp:         g.CoOp,
		Delisted:     g.IsDelisted,
		LastSyncedAt: g.LastSyncedAt,
	}
}

func detailFrom(d *domain.SteamGameDetail) GameDetail {
	return GameDetail{
		Game: gameFrom(d.Game),
		Achievements: listOf(d.Achievements, func(a domain.Achievement) Achievement {
			return Achievement{
				Name:          a.DisplayName,
				Description:   a.Description,
				IconURL:       a.IconURL,
				Achieved:      a.Achieved,
				GlobalPercent: a.GlobalPercent,
			}
		}),
	}
}

func libraryFrom(o *domain.SteamOverview) Library {
	labels := services.DistributionLabels()
	counts := make([]Count, len(o.Distribution))
	for i, games := range o.Distribution {
		counts[i] = Count{Label: labels[i], Games: games}
	}
	return Library{
		NotStarted:   listOf(o.NotStarted, gameFrom),
		InProgress:   listOf(o.InProgress, gameFrom),
		Completed:    listOf(o.Completed, gameFrom),
		CurrentRate:  percent(o.CurrentRate),
		RealRate:     percent(o.RealRate),
		Distribution: counts,
	}
}

func recentFrom(g domain.RecentGame) RecentGame {
	return RecentGame{
		Art:          Art{g.ImageURL, g.SmallCapsuleURL, g.HeaderURL},
		ID:           g.ID,
		Name:         g.Name,
		Playtime:     g.Playtime,
		Completion:   percent(g.CompletionRate),
		LastPlayedAt: g.LastPlayed,
	}
}

func wishlistFrom(w domain.WishlistItem) WishlistGame {
	return WishlistGame{
		Art:  Art{w.ImageURL, w.SmallCapsuleURL, w.HeaderURL},
		ID:   w.ID,
		Name: w.Name,
	}
}

func seriesFrom(s domain.Series) Series {
	return Series{
		ID:   s.QID,
		Name: s.Name,
		Games: listOf(s.Games, func(g domain.SeriesGame) SeriesGame {
			return SeriesGame{
				ID:         g.ID,
				Name:       g.Name,
				Completion: percent(g.CompletionRate),
				Played:     g.Playtime > 0,
				Position:   g.Position,
			}
		}),
		Played:     s.PlayedCount,
		Completed:  s.CompletedCount,
		Completion: percent(s.CompletionRate),
	}
}

// listOf converts a list; an empty one becomes [], not null.
func listOf[In, Out any](in []In, convert func(In) Out) []Out {
	out := make([]Out, len(in))
	for i, item := range in {
		out[i] = convert(item)
	}
	return out
}
