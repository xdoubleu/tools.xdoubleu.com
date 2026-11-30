package models

// SeriesEntry records that a user wants a series; Dropped parks it.
type SeriesEntry struct {
	Name    string
	Dropped bool
}
