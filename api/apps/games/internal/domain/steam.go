package domain

import (
	"fmt"
	"math"
	"time"
)

type Game struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	IsDelisted bool   `json:"isDelisted"`
	// InCompletionAverage is false only for a delisted game whose full
	// achievement set a single listed game carries.
	InCompletionAverage bool       `json:"inCompletionAverage"`
	CompletionRate      string     `json:"completionRate"`
	Contribution        string     `json:"contribution"`
	Playtime            int        `json:"playtime"`
	ImageURL            string     `json:"imageUrl"`
	SmallCapsuleURL     string     `json:"smallCapsuleUrl"`
	HeaderURL           string     `json:"headerUrl"`
	LastSyncedAt        time.Time  `json:"lastSyncedAt"`
	Favourite           bool       `json:"favourite"`
	CoOp                bool       `json:"coOp"`
	LastPlayed          *time.Time `json:"lastPlayed"`
}

type Achievement struct {
	Name          string     `json:"name"`
	DisplayName   string     `json:"displayName"`
	Description   string     `json:"description"`
	IconURL       string     `json:"iconUrl"`
	GameID        int        `json:"gameId"`
	Achieved      bool       `json:"achieved"`
	UnlockTime    *time.Time `json:"unlockTime"`
	GlobalPercent *float64   `json:"globalPercent"`
}

// RecentGame is a recently played game.
type RecentGame struct {
	ID              int       `json:"id"`
	Name            string    `json:"name"`
	CompletionRate  string    `json:"completionRate"`
	Playtime        int       `json:"playtime"`
	LastPlayed      time.Time `json:"lastPlayed"`
	ImageURL        string    `json:"imageUrl"`
	SmallCapsuleURL string    `json:"smallCapsuleUrl"`
	HeaderURL       string    `json:"headerUrl"`
}

func (a Achievement) HasGlobalPercent() bool {
	return a.GlobalPercent != nil
}

func (a Achievement) GlobalPercentValue() float64 {
	if a.GlobalPercent == nil {
		return 0
	}
	return *a.GlobalPercent
}

func (game *Game) SetCalculatedInfo(achievements []Achievement, totalGames int) {
	achieved := 0
	total := 0

	for _, achievement := range achievements {
		total++

		if achievement.Achieved {
			achieved++
		}
	}

	if total == 0 {
		game.CompletionRate = "0.00"
		game.Contribution = "0.0000"
		return
	}

	game.CompletionRate = CalculateAvgCompletionRate(float64(achieved), total)

	const percentage = 100.0
	game.Contribution = fmt.Sprintf("%.4f", percentage/float64(totalGames*total))
}

func CalculateAvgCompletionRate(percentageSum float64, totalGames int) string {
	const percentagePrecision = 100
	const doublePercentagePrecision = 10000
	return fmt.Sprintf(
		"%.2f",
		math.Floor(
			percentageSum/float64(totalGames)*doublePercentagePrecision,
		)/percentagePrecision,
	)
}

// WishlistItem is a game on the user's Steam wishlist.
type WishlistItem struct {
	ID              int        `json:"id"`
	Name            string     `json:"name"`
	ImageURL        string     `json:"imageUrl"`
	SmallCapsuleURL string     `json:"smallCapsuleUrl"`
	HeaderURL       string     `json:"headerUrl"`
	Priority        int        `json:"priority"`
	AddedAt         *time.Time `json:"addedAt"`
}

// SeriesGame is an owned game placed in a Wikidata series.
type SeriesGame struct {
	Game
	SeriesQID   string
	SeriesLabel string
	// Position is Wikidata's series ordinal as text; empty when unknown.
	Position string
}

// Series groups a user's owned games by Wikidata series.
type Series struct {
	QID            string
	Name           string
	Games          []SeriesGame
	PlayedCount    int
	CompletedCount int
	CompletionRate string
}
