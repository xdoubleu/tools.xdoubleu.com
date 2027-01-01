package mcp

import (
	"time"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
)

// SearchResult is a TMDB match, as the MCP tools return it.
type SearchResult struct {
	MediaType     string  `json:"media_type"`
	TMDBID        int64   `json:"tmdb_id"`
	Title         string  `json:"title"`
	OriginalTitle string  `json:"original_title"`
	ReleaseDate   string  `json:"release_date"`
	PosterPath    string  `json:"poster_path"`
	Status        *string `json:"status,omitempty"`
}

// BacklogEntry is one title on a user's list.
type BacklogEntry struct {
	ID            string   `json:"id"`
	MediaType     string   `json:"media_type"`
	TMDBID        int64    `json:"tmdb_id"`
	Title         string   `json:"title"`
	OriginalTitle string   `json:"original_title"`
	ReleaseDate   string   `json:"release_date"`
	PosterPath    string   `json:"poster_path"`
	Genres        []string `json:"genres"`
	Runtime       *int     `json:"runtime,omitempty"`
	SeasonCount   *int     `json:"season_count,omitempty"`
	Status        string   `json:"status"`
	WatchedAt     []string `json:"watched_at"`
	AddedAt       string   `json:"added_at"`
	UpdatedAt     string   `json:"updated_at"`
	Rating        *int     `json:"rating,omitempty"`
	HasNewSeason  bool     `json:"has_new_season"`
	OnMyServices  bool     `json:"on_my_services"`
}

// Season is a season of a series, with the user's watches of it.
type Season struct {
	Number       int      `json:"number"`
	Name         string   `json:"name"`
	AirDate      string   `json:"air_date"`
	EpisodeCount int      `json:"episode_count"`
	WatchedAt    []string `json:"watched_at"`
	Aired        bool     `json:"aired"`
}

// Provider is a way to watch the title in Belgium.
type Provider struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	LogoPath string `json:"logo_path"`
	Mine     bool   `json:"mine"`
}

// ProviderOffers groups the providers of one offer type.
type ProviderOffers struct {
	OfferType string     `json:"offer_type"`
	Providers []Provider `json:"providers"`
}

// MonthWatches is the dated watches of one month.
type MonthWatches struct {
	Month   string `json:"month"`
	Movies  int    `json:"movies"`
	Seasons int    `json:"seasons"`
}

// GenreCount is how many watched titles have a genre.
type GenreCount struct {
	Genre string `json:"genre"`
	Count int    `json:"count"`
}

type SearchTitlesResponse struct {
	Results []SearchResult `json:"results"`
}

type ListBacklogResponse struct {
	Entries []BacklogEntry `json:"entries"`
	HasMore bool           `json:"has_more"`
}

type GetTitleResponse struct {
	Entry     BacklogEntry     `json:"entry"`
	Overview  string           `json:"overview"`
	Seasons   []Season         `json:"seasons"`
	Offers    []ProviderOffers `json:"offers"`
	WatchLink string           `json:"watch_link"`
}

type AddTitleResponse struct {
	Entry BacklogEntry `json:"entry"`
}

type SetStatusResponse struct {
	Entry BacklogEntry `json:"entry"`
}

type RemoveTitleResponse struct{}

type GetStatsResponse struct {
	Months         []MonthWatches `json:"months"`
	Genres         []GenreCount   `json:"genres"`
	Ratings        []int          `json:"ratings"`
	MoviesWatched  int            `json:"movies_watched"`
	SeriesWatched  int            `json:"series_watched"`
	SeasonsWatched int            `json:"seasons_watched"`
}

type GetSettingsResponse struct {
	ProviderIDs []int64 `json:"provider_ids"`
}

func formatDate(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.DateOnly)
}

func watches(watchedAt []*time.Time) []string {
	out := make([]string, len(watchedAt))
	for i, w := range watchedAt {
		if w != nil {
			out[i] = w.Format(time.RFC3339)
		}
	}
	return out
}

func optionalInt(n *int) *int {
	if n == nil {
		return nil
	}
	v := *n
	return &v
}

func seasonFrom(s domain.Season) Season {
	return Season{
		Number:       s.Number,
		Name:         s.Name,
		AirDate:      formatDate(s.AirDate),
		EpisodeCount: s.EpisodeCount,
		WatchedAt:    watches(s.WatchedAt),
		Aired:        s.HasAired,
	}
}

// seasonsFrom maps seasons the service loaded, so Aired is as of its clock.
func seasonsFrom(seasons []domain.Season) []Season {
	out := make([]Season, len(seasons))
	for i, s := range seasons {
		out[i] = seasonFrom(s)
	}
	return out
}

func offersFrom(providers []domain.Provider) []ProviderOffers {
	out := []ProviderOffers{}
	for _, p := range providers {
		if n := len(out); n == 0 || out[n-1].OfferType != p.OfferType {
			out = append(out, ProviderOffers{
				OfferType: p.OfferType,
				Providers: []Provider{},
			})
		}
		last := &out[len(out)-1]
		last.Providers = append(last.Providers, Provider{
			ID: p.ID, Name: p.Name, LogoPath: p.LogoPath, Mine: p.Mine,
		})
	}
	return out
}

func entryFrom(e *domain.Entry) BacklogEntry {
	genres := e.Title.Genres
	if genres == nil {
		genres = []string{}
	}
	return BacklogEntry{
		ID:            e.ID.String(),
		MediaType:     e.Title.MediaType,
		TMDBID:        e.Title.TMDBID,
		Title:         e.Title.Title,
		OriginalTitle: e.Title.OriginalTitle,
		ReleaseDate:   formatDate(e.Title.ReleaseDate),
		PosterPath:    e.Title.PosterPath,
		Genres:        genres,
		Runtime:       optionalInt(e.Title.Runtime),
		SeasonCount:   optionalInt(e.Title.SeasonCount),
		Status:        e.Status,
		WatchedAt:     watches(e.WatchedAt),
		AddedAt:       e.AddedAt.Format(time.RFC3339),
		UpdatedAt:     e.UpdatedAt.Format(time.RFC3339),
		Rating:        optionalInt(e.Rating),
		HasNewSeason:  e.HasNewSeason,
		OnMyServices:  e.OnMyServices,
	}
}

func entriesFrom(entries []domain.Entry) []BacklogEntry {
	out := make([]BacklogEntry, len(entries))
	for i := range entries {
		out[i] = entryFrom(&entries[i])
	}
	return out
}

func searchResultsFrom(results []domain.SearchResult) []SearchResult {
	out := make([]SearchResult, len(results))
	for i, r := range results {
		out[i] = SearchResult{
			MediaType:     r.Title.MediaType,
			TMDBID:        r.Title.TMDBID,
			Title:         r.Title.Title,
			OriginalTitle: r.Title.OriginalTitle,
			ReleaseDate:   formatDate(r.Title.ReleaseDate),
			PosterPath:    r.Title.PosterPath,
			Status:        r.Status,
		}
	}
	return out
}

func statsFrom(stats *domain.Stats) *GetStatsResponse {
	months := make([]MonthWatches, len(stats.Months))
	for i, m := range stats.Months {
		months[i] = MonthWatches{
			Month: m.Month, Movies: m.Movies, Seasons: m.Seasons,
		}
	}
	genres := make([]GenreCount, len(stats.Genres))
	for i, g := range stats.Genres {
		genres[i] = GenreCount{Genre: g.Genre, Count: g.Count}
	}
	ratings := make([]int, len(stats.Ratings))
	copy(ratings, stats.Ratings[:])
	return &GetStatsResponse{
		Months:         months,
		Genres:         genres,
		Ratings:        ratings,
		MoviesWatched:  stats.MoviesWatched,
		SeriesWatched:  stats.SeriesWatched,
		SeasonsWatched: stats.SeasonsWatched,
	}
}
