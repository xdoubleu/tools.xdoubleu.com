package domain

// WikidataGap is a library game missing Wikidata data.
type WikidataGap struct {
	GameID      int
	Name        string
	QID         string
	SeriesQID   string
	SeriesLabel string
	// Gap is "no_item", "no_series" or "no_position".
	Gap string
}

// WikidataSeries is one stored series lookup.
type WikidataSeries struct {
	SteamAppID  int
	QID         string
	SeriesQID   string
	SeriesLabel string
	Position    string
}
