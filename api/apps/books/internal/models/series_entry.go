package models

import (
	"time"

	"github.com/google/uuid"
)

// SeriesEntry records that a user wants a series; Dropped parks it and
// NotASeries marks a publisher's line that isn't read as a series.
type SeriesEntry struct {
	Name       string
	Dropped    bool
	NotASeries bool
}

// SeriesSources is a book with the series each source gave it; a nil name
// means that source has none. Hardcover's is the one the user sees.
type SeriesSources struct {
	BookID            uuid.UUID
	Title             string
	Authors           []string
	ISBN13            *string
	HardcoverName     *string
	HardcoverPosition *float64
	WikidataName      *string
	WikidataPosition  *float64
	// WikidataCheckedAt is nil until Wikidata was asked about the book.
	WikidataCheckedAt *time.Time
}
