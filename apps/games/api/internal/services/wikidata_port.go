package services

import (
	"context"
)

// SeriesEntry is a game's place in a series. A zero SeriesQID means the game has
// a Wikidata item but is in no series.
type SeriesEntry struct {
	SteamAppID  int
	QID         string
	SeriesQID   string
	SeriesLabel string
	Position    string
}

// SeriesSource looks up series membership by Steam app id.
type SeriesSource interface {
	// SeriesBySteamID returns an Entry for each id Wikidata knows; unknown ids
	// are absent. One batched query serves all ids.
	SeriesBySteamID(ctx context.Context, ids []int) (map[int]SeriesEntry, error)
}
