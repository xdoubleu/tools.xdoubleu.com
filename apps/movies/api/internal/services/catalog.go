package services

import (
	"context"
	"errors"
	"time"
)

// ErrNotInCatalog is returned when the catalog has no title with the ID.
var ErrNotInCatalog = errors.New("tmdb: title not found")

// Catalog is the port to the movie database behind the backlog.
type Catalog interface {
	// Search returns movies and series matching query; people are dropped.
	Search(ctx context.Context, query string) ([]CatalogTitle, error)
	// GetMovie returns ErrNotInCatalog for an unknown ID.
	GetMovie(ctx context.Context, id int64) (*CatalogTitle, error)
	// GetSeries returns ErrNotInCatalog for an unknown ID.
	GetSeries(ctx context.Context, id int64) (*CatalogTitle, error)
	// ListRegionProviders returns the providers TMDB lists for Belgium for
	// movies and series together, by display priority.
	ListRegionProviders(ctx context.Context) ([]CatalogRegionProvider, error)
}

// CatalogProvider is one way to watch a title in Belgium.
type CatalogProvider struct {
	ID              int64
	Name            string
	LogoPath        string
	OfferType       string
	DisplayPriority int
}

// CatalogTitle is a movie or series. ReleaseDate is the first air date for series,
// nil when TMDB has none. Overview, Genres, Runtime, SeasonCount, Seasons,
// WatchLink and Providers are only set by GetMovie/GetSeries.
type CatalogTitle struct {
	MediaType     string
	TMDBID        int64
	Title         string
	OriginalTitle string
	ReleaseDate   *time.Time
	PosterPath    string
	Overview      string
	Genres        []string
	Runtime       *int
	SeasonCount   *int
	Seasons       []CatalogSeason
	// WatchLink is TMDB's watch page for Belgium, not a streaming service.
	WatchLink string
	Providers []CatalogProvider
	// VoteCount is how many TMDB users rated it.
	VoteCount int
}

// CatalogSeason is one season of a series; Number 0 is TMDB's "Specials".
type CatalogSeason struct {
	Number       int
	Name         string
	AirDate      *time.Time
	EpisodeCount int
}

// CatalogRegionProvider is a provider TMDB lists for Belgium, whatever it offers.
type CatalogRegionProvider struct {
	ID       int64
	Name     string
	LogoPath string
}
