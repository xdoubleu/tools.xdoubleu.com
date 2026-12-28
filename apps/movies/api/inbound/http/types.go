package http

import (
	"time"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
)

// Work is a movie or series as TMDB knows it.
type Work struct {
	Type          string `json:"type"                  enum:"movie,series"`
	TMDBID        int64  `json:"tmdbId"`
	Title         string `json:"title"`
	OriginalTitle string `json:"originalTitle"`
	// Left out when TMDB has none.
	ReleaseDate *Day   `json:"releaseDate,omitempty" format:"date"`
	PosterPath  string `json:"posterPath"`
}

// Title is a movie or series on a list.
type Title struct {
	Work

	ID     string `json:"id"`
	Status string `json:"status"           enum:"want,watching,watched,dropped"`
	// From 1 to 5; left out when not rated.
	Rating *int `json:"rating,omitempty"`
	// A series watched to the end, of which a season came out since.
	NewSeason    bool `json:"newSeason"`
	OnMyServices bool `json:"onMyServices"`
}

// Titles is one page of a list.
type Titles struct {
	Titles []Title `json:"titles" nullable:"false"`
	More   bool    `json:"more"`
}

// Watch is one time something was watched.
type Watch struct {
	// Left out when that is unknown.
	At *time.Time `json:"at,omitempty"`
}

// Season is a season of a series, with the times it was watched.
type Season struct {
	// 0 is the specials, which don't count for the status.
	Number   int     `json:"number"`
	Name     string  `json:"name"`
	AirDate  *Day    `json:"airDate,omitempty" format:"date"`
	Aired    bool    `json:"aired"`
	Episodes int     `json:"episodes"`
	Watches  []Watch `json:"watches"                         nullable:"false"`
}

// Offer is a service that has a title in Belgium.
type Offer struct {
	Service

	Type string `json:"type" enum:"flatrate,free,ads,rent,buy"`
}

// Service is a streaming service.
type Service struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	LogoPath string `json:"logoPath"`
	// One the visitor said to have, and that needs no extra payment.
	Mine bool `json:"mine"`
}

// Detail is everything about a title on a list.
type Detail struct {
	Title

	Overview string   `json:"overview"`
	Genres   []string `json:"genres"                nullable:"false"`
	// In minutes.
	Runtime     *int `json:"runtime,omitempty"`
	SeasonCount *int `json:"seasonCount,omitempty"`
	// Of a movie; a series has them per season.
	Watches []Watch  `json:"watches"               nullable:"false"`
	Seasons []Season `json:"seasons"               nullable:"false"`
	Offers  []Offer  `json:"offers"                nullable:"false"`
	// The page of TMDB about where to watch it; may be empty.
	WatchLink string `json:"watchLink"`
}

// Found is a movie or series that a search found.
type Found struct {
	Work

	// Left out when it isn't on the list.
	Status *string `json:"status,omitempty"`
}

// Stats sums up what someone watched.
type Stats struct {
	// The last twelve months, the oldest first, by the clock in Brussels.
	Months []Month `json:"months" nullable:"false"`
	// The ten most watched.
	Genres []Genre `json:"genres" nullable:"false"`
	// How many titles have 1 star, 2 stars, up to 5.
	Ratings        []int `json:"ratings"        nullable:"false"`
	MoviesWatched  int   `json:"moviesWatched"`
	SeriesWatched  int   `json:"seriesWatched"`
	SeasonsWatched int   `json:"seasonsWatched"`
}

// Month is what was watched in a month, such as "2026-12".
type Month struct {
	Month   string `json:"month"`
	Movies  int    `json:"movies"`
	Seasons int    `json:"seasons"`
}

// Genre is how many watched titles are of a genre.
type Genre struct {
	Name   string `json:"name"`
	Titles int    `json:"titles"`
}

func workFrom(t domain.Title) Work {
	return Work{
		Type:          t.MediaType,
		TMDBID:        t.TMDBID,
		Title:         t.Title,
		OriginalTitle: t.OriginalTitle,
		ReleaseDate:   (*Day)(t.ReleaseDate),
		PosterPath:    t.PosterPath,
	}
}

func titleFrom(e domain.Entry) Title {
	return Title{
		Work:         workFrom(e.Title),
		ID:           e.ID.String(),
		Status:       e.Status,
		Rating:       e.Rating,
		NewSeason:    e.HasNewSeason,
		OnMyServices: e.OnMyServices,
	}
}

func watchFrom(at *time.Time) Watch { return Watch{At: at} }

func detailFrom(e *domain.Entry) Detail {
	return Detail{
		Title:       titleFrom(*e),
		Overview:    e.Title.Overview,
		Genres:      listOf(e.Title.Genres, func(name string) string { return name }),
		Runtime:     e.Title.Runtime,
		SeasonCount: e.Title.SeasonCount,
		Watches:     listOf(e.WatchedAt, watchFrom),
		Seasons: listOf(e.Seasons, func(s domain.Season) Season {
			return Season{
				Number:   s.Number,
				Name:     s.Name,
				AirDate:  (*Day)(s.AirDate),
				Aired:    s.HasAired,
				Episodes: s.EpisodeCount,
				Watches:  listOf(s.WatchedAt, watchFrom),
			}
		}),
		Offers: listOf(e.Providers, func(p domain.Provider) Offer {
			return Offer{
				Service: Service{
					ID: p.ID, Name: p.Name, LogoPath: p.LogoPath, Mine: p.Mine,
				},
				Type: p.OfferType,
			}
		}),
		WatchLink: e.Title.WatchLink,
	}
}

func foundFrom(r domain.SearchResult) Found {
	return Found{Work: workFrom(r.Title), Status: r.Status}
}

func statsFrom(s *domain.Stats) Stats {
	return Stats{
		Months: listOf(s.Months, func(m domain.MonthWatches) Month {
			return Month(m)
		}),
		Genres: listOf(s.Genres, func(g domain.GenreCount) Genre {
			return Genre{Name: g.Genre, Titles: g.Count}
		}),
		Ratings:        s.Ratings[:],
		MoviesWatched:  s.MoviesWatched,
		SeriesWatched:  s.SeriesWatched,
		SeasonsWatched: s.SeasonsWatched,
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
