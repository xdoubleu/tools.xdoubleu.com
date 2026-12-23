package movies

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"tools.xdoubleu.com/apps/internal/domain/consumption"
	"tools.xdoubleu.com/apps/movies/api/internal/domain"
	iapp "tools.xdoubleu.com/internal/app"
)

const posterBaseURL = "https://image.tmdb.org/t/p/w185"

// FindTitle looks a recommended movie or series ("movie" or "series") up on
// TMDB, for the taste app; nil when TMDB has no title of that name. A match
// of year wins over the first match. Known is set when it is in userID's
// backlog, and OnMyServices when it isn't and streams on their services.
func (a *Movies) FindTitle(
	ctx context.Context,
	userID, mediaType, title string,
	year int,
) (*consumption.CatalogMatch, error) {
	results, err := a.services.Movies.Search(ctx, userID, title)
	if err != nil {
		return nil, err
	}
	best := pickTitle(results, mediaType, title, year)
	if best == nil {
		return nil, nil //nolint:nilnil // no match is not an error
	}
	t := best.Title
	path := "movie"
	if t.MediaType == mediaSeries {
		path = "tv"
	}
	poster := ""
	if t.PosterPath != "" {
		poster = posterBaseURL + t.PosterPath
	}
	known := best.Status != nil
	onMyServices := !known && a.streamsOnMyServices(ctx, userID, t)
	return &consumption.CatalogMatch{
		Ref:          titleRef(t.MediaType, t.TMDBID),
		Title:        t.Title,
		Creator:      "",
		Year:         releaseYear(t),
		ImageURL:     poster,
		URL:          fmt.Sprintf("https://www.themoviedb.org/%s/%d", path, t.TMDBID),
		Known:        known,
		OnMyServices: onMyServices,
		Audience:     &best.VoteCount,
	}, nil
}

// streamsOnMyServices reports whether t streams on userID's services; a
// failed lookup reads as not, and is logged.
func (a *Movies) streamsOnMyServices(
	ctx context.Context,
	userID string,
	t domain.Title,
) bool {
	on, err := a.services.Movies.StreamsOnMyServices(
		ctx, userID, domain.TitleKey{MediaType: t.MediaType, TMDBID: t.TMDBID},
	)
	if err != nil {
		a.Logger.WarnContext(ctx, "streaming providers lookup failed",
			slog.Int64("tmdb_id", t.TMDBID), slog.Any("error", err))
	}
	return on
}

// WantTitle adds the title a FindTitle ref names to userID's backlog as want,
// unless it is already there; for the taste app.
func (a *Movies) WantTitle(ctx context.Context, userID, ref string) error {
	mediaType, id, _ := strings.Cut(ref, ":")
	tmdbID, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return &iapp.HTTPError{Status: http.StatusBadRequest, Message: "invalid title ref"}
	}
	return a.services.Movies.Want(
		ctx, userID, domain.TitleKey{MediaType: mediaType, TMDBID: tmdbID},
	)
}

// MarkTitleSeen logs the title a FindTitle ref names as watched with seen's
// rating, adding it to userID's backlog when absent; for the taste app.
func (a *Movies) MarkTitleSeen(
	ctx context.Context,
	userID, ref string,
	seen consumption.Seen,
) error {
	mediaType, id, _ := strings.Cut(ref, ":")
	tmdbID, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return &iapp.HTTPError{Status: http.StatusBadRequest, Message: "invalid title ref"}
	}
	entry, _, err := a.services.Movies.Ensure(ctx, userID, mediaType, tmdbID)
	if err != nil {
		return err
	}
	if entry.Status != domain.StatusWatched {
		if entry, err = a.services.Movies.SetStatus(
			ctx, userID, entry.ID, domain.StatusWatched, seen.UnknownDate,
		); err != nil {
			return err
		}
	}
	if seen.Rating == 0 {
		return nil
	}
	_, err = a.services.Movies.SetRating(ctx, userID, entry.ID, &seen.Rating)
	return err
}

// titleRef is a title's catalog ref: its media type and TMDB id.
func titleRef(mediaType string, tmdbID int64) string {
	return mediaType + ":" + strconv.FormatInt(tmdbID, 10)
}

// pickTitle prefers an exact title (or original title) of the media type,
// the one released in year first, else a match once a subtitle is dropped.
func pickTitle(
	results []domain.SearchResult,
	mediaType, title string,
	year int,
) *domain.SearchResult {
	var best *domain.SearchResult
	var names []string
	var indices []int
	for i, r := range results {
		t := r.Title
		if t.MediaType != mediaType {
			continue
		}
		names, indices = append(names, t.Title), append(indices, i)
		exact := consumption.SameTitle(t.Title, title) ||
			consumption.SameTitle(t.OriginalTitle, title)
		if exact && (best == nil ||
			(releaseYear(t) == year && releaseYear(best.Title) != year)) {
			best = &results[i]
		}
	}
	if best == nil {
		if i := consumption.BestTitle(names, title); i >= 0 {
			best = &results[indices[i]]
		}
	}
	return best
}

func releaseYear(t domain.Title) int {
	if t.ReleaseDate == nil {
		return 0
	}
	return t.ReleaseDate.Year()
}
