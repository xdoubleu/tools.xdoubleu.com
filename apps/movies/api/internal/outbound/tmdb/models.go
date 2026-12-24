package tmdb

import (
	"time"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
	"tools.xdoubleu.com/apps/movies/api/internal/services"
)

// watchRegion is the only region providers are kept for.
const watchRegion = "BE"

// justWatchProviderID is TMDB's "JustWatch TV" pseudo-provider.
const justWatchProviderID = 2285

type searchResponse struct {
	Results []searchResult `json:"results"`
}

type searchResult struct {
	MediaType     string `json:"media_type"`
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	Name          string `json:"name"`
	OriginalTitle string `json:"original_title"`
	OriginalName  string `json:"original_name"`
	OriginalLang  string `json:"original_language"`
	ReleaseDate   string `json:"release_date"`
	FirstAirDate  string `json:"first_air_date"`
	PosterPath    string `json:"poster_path"`
	VoteCount     int    `json:"vote_count"`
}

type genre struct {
	Name string `json:"name"`
}

type regionProviderList struct {
	Results []struct {
		ProviderID      int64          `json:"provider_id"`
		ProviderName    string         `json:"provider_name"`
		LogoPath        string         `json:"logo_path"`
		DisplayPriority map[string]int `json:"display_priorities"`
	} `json:"results"`
}

// merge adds the list's Belgian providers to into, keeping the best
// (lowest) display priority per provider.
func (l regionProviderList) merge(into map[int64]priorityProvider) {
	for _, r := range l.Results {
		prio, ok := r.DisplayPriority[watchRegion]
		if !ok || r.ProviderID == justWatchProviderID {
			continue
		}
		if cur, seen := into[r.ProviderID]; seen && cur.priority <= prio {
			continue
		}
		into[r.ProviderID] = priorityProvider{
			CatalogRegionProvider: services.CatalogRegionProvider{
				ID: r.ProviderID, Name: r.ProviderName, LogoPath: r.LogoPath,
			},
			priority: prio,
		}
	}
}

type priorityProvider struct {
	services.CatalogRegionProvider
	priority int
}

type providerEntry struct {
	ProviderID      int64  `json:"provider_id"`
	ProviderName    string `json:"provider_name"`
	LogoPath        string `json:"logo_path"`
	DisplayPriority int    `json:"display_priority"`
}

// regionProviders is one region's offers; TMDB omits the empty keys.
type regionProviders struct {
	Link     string          `json:"link"`
	Flatrate []providerEntry `json:"flatrate"`
	Free     []providerEntry `json:"free"`
	Ads      []providerEntry `json:"ads"`
	Rent     []providerEntry `json:"rent"`
	Buy      []providerEntry `json:"buy"`
}

type watchProviders struct {
	Results map[string]regionProviders `json:"results"`
}

// toProviders returns the Belgian watch link and offers, without the
// JustWatch pseudo-provider.
func (w watchProviders) toProviders() (string, []services.CatalogProvider) {
	r := w.Results[watchRegion]
	var out []services.CatalogProvider
	for _, group := range []struct {
		offer   string
		entries []providerEntry
	}{
		{domain.OfferFlatrate, r.Flatrate},
		{domain.OfferFree, r.Free},
		{domain.OfferAds, r.Ads},
		{domain.OfferRent, r.Rent},
		{domain.OfferBuy, r.Buy},
	} {
		for _, e := range group.entries {
			if e.ProviderID == justWatchProviderID {
				continue
			}
			out = append(out, services.CatalogProvider{
				ID:              e.ProviderID,
				Name:            e.ProviderName,
				LogoPath:        e.LogoPath,
				OfferType:       group.offer,
				DisplayPriority: e.DisplayPriority,
			})
		}
	}
	return r.Link, out
}

type movieResponse struct {
	ID            int64   `json:"id"`
	Title         string  `json:"title"`
	OriginalTitle string  `json:"original_title"`
	OriginalLang  string  `json:"original_language"`
	ReleaseDate   string  `json:"release_date"`
	PosterPath    string  `json:"poster_path"`
	Overview      string  `json:"overview"`
	Genres        []genre `json:"genres"`
	Runtime       int     `json:"runtime"`
	VoteCount     int     `json:"vote_count"`

	WatchProviders watchProviders `json:"watch/providers"`
}

type seriesResponse struct {
	ID              int64   `json:"id"`
	Name            string  `json:"name"`
	OriginalName    string  `json:"original_name"`
	OriginalLang    string  `json:"original_language"`
	FirstAirDate    string  `json:"first_air_date"`
	PosterPath      string  `json:"poster_path"`
	Overview        string  `json:"overview"`
	Genres          []genre `json:"genres"`
	NumberOfSeasons int     `json:"number_of_seasons"`
	VoteCount       int     `json:"vote_count"`

	WatchProviders watchProviders `json:"watch/providers"`
	Seasons        []struct {
		SeasonNumber int    `json:"season_number"`
		Name         string `json:"name"`
		AirDate      string `json:"air_date"`
		EpisodeCount int    `json:"episode_count"`
	} `json:"seasons"`
}

func parseDate(s string) *time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return nil
	}
	return &d
}

func genreNames(gs []genre) []string {
	names := make([]string, 0, len(gs))
	for _, g := range gs {
		if g.Name != "" {
			names = append(names, g.Name)
		}
	}
	return names
}

func positive(n int) *int {
	if n <= 0 {
		return nil
	}
	return &n
}

func (r searchResult) toTitle() (services.CatalogTitle, bool) {
	//nolint:exhaustruct // detail-only fields stay empty for search results
	t := services.CatalogTitle{
		TMDBID:     r.ID,
		PosterPath: r.PosterPath,
		VoteCount:  r.VoteCount,
	}
	switch r.MediaType {
	case "movie":
		t.MediaType = domain.MediaTypeMovie
		t.Title, t.OriginalTitle = r.Title, r.OriginalTitle
		t.Title = displayTitle(t.Title, t.OriginalTitle, r.OriginalLang)
		t.ReleaseDate = parseDate(r.ReleaseDate)
	case "tv":
		t.MediaType = domain.MediaTypeSeries
		t.Title, t.OriginalTitle = r.Name, r.OriginalName
		t.Title = displayTitle(t.Title, t.OriginalTitle, r.OriginalLang)
		t.ReleaseDate = parseDate(r.FirstAirDate)
	default:
		return t, false
	}
	return t, true
}

func (r movieResponse) toTitle() services.CatalogTitle {
	link, providers := r.WatchProviders.toProviders()
	return services.CatalogTitle{
		MediaType:     domain.MediaTypeMovie,
		TMDBID:        r.ID,
		Title:         displayTitle(r.Title, r.OriginalTitle, r.OriginalLang),
		OriginalTitle: r.OriginalTitle,
		ReleaseDate:   parseDate(r.ReleaseDate),
		PosterPath:    r.PosterPath,
		Overview:      r.Overview,
		Genres:        genreNames(r.Genres),
		Runtime:       positive(r.Runtime),
		SeasonCount:   nil,
		Seasons:       nil,
		WatchLink:     link,
		Providers:     providers,
		VoteCount:     r.VoteCount,
	}
}

func (r seriesResponse) toTitle() services.CatalogTitle {
	link, providers := r.WatchProviders.toProviders()
	seasons := make([]services.CatalogSeason, len(r.Seasons))
	for i, s := range r.Seasons {
		seasons[i] = services.CatalogSeason{
			Number:       s.SeasonNumber,
			Name:         s.Name,
			AirDate:      parseDate(s.AirDate),
			EpisodeCount: s.EpisodeCount,
		}
	}
	return services.CatalogTitle{
		MediaType:     domain.MediaTypeSeries,
		TMDBID:        r.ID,
		Title:         displayTitle(r.Name, r.OriginalName, r.OriginalLang),
		OriginalTitle: r.OriginalName,
		ReleaseDate:   parseDate(r.FirstAirDate),
		PosterPath:    r.PosterPath,
		Overview:      r.Overview,
		Genres:        genreNames(r.Genres),
		Runtime:       nil,
		SeasonCount:   positive(r.NumberOfSeasons),
		Seasons:       seasons,
		WatchLink:     link,
		Providers:     providers,
		VoteCount:     r.VoteCount,
	}
}

// displayTitle keeps the original title for Dutch productions and the English
// title for everything else.
func displayTitle(english, original, lang string) string {
	if lang == "nl" && original != "" {
		return original
	}
	return english
}
