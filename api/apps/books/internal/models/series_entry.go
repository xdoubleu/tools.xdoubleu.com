package models

// SeriesEntry records that a user wants a series; Dropped parks it and
// NotASeries marks a publisher's line that isn't read as a series.
type SeriesEntry struct {
	Name       string
	Dropped    bool
	NotASeries bool
}
