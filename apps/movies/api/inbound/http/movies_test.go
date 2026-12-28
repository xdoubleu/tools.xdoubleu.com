package http_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	movieshttp "tools.xdoubleu.com/apps/movies/api/inbound/http"
)

func TestList(t *testing.T) {
	c := newClient(t)
	c.add("movie", matrix, "watched")
	c.add("series", breakingBad, "want")
	c.add("movie", 129, "want")

	const theMatrix, series, spirited = "The Matrix", "Breaking Bad", "Spirited Away"
	assert.Equal(t, []string{spirited, series, theMatrix}, c.names(""))
	assert.Equal(t, []string{series, spirited, theMatrix}, c.names("?sort=title"))
	assert.Equal(t, []string{theMatrix}, c.names("?status=watched"))
	assert.Equal(t, []string{series}, c.names("?type=series"))
	assert.Equal(t, []string{spirited}, c.names("?search=AWAY"))
	// A percent sign is one, not a wildcard.
	assert.Empty(t, c.names("?search=%25"))
	assert.Empty(t, c.names("?newSeason=true"))

	page := read[movieshttp.Titles](c, "/titles?limit=2")
	assert.Len(t, page.Titles, 2)
	assert.True(t, page.More)
	page = read[movieshttp.Titles](c, "/titles?limit=2&offset=2")
	assert.Len(t, page.Titles, 1)
	assert.False(t, page.More)

	for _, query := range []string{
		"?status=seen", "?type=book", "?sort=size", "?limit=0", "?offset=-1", "?list=x",
	} {
		assert.Equal(t, refused, c.status(get, "/titles"+query, nil), query)
	}
}

func TestTitle(t *testing.T) {
	c := newClient(t)
	added := c.add("movie", matrix, "want")
	path := "/titles/" + added.ID
	got := read[movieshttp.Detail](c, path)
	assert.Equal(t, "The Matrix", got.Title.Title)
	assert.Equal(t, "Neo learns the truth.", got.Overview)
	assert.Equal(t, []string{"Action", "Science Fiction"}, got.Genres)
	require.Len(t, got.Offers, 3)
	assert.Equal(t, "flatrate", got.Offers[0].Type)
	require.NotNil(t, got.ReleaseDate)
	assert.Equal(t, "1999-03-30", time.Time(*got.ReleaseDate).Format(time.DateOnly))

	assert.Equal(t, "dropped",
		c.change(put, path+"/status", body{"status": "dropped"}).Status)
	assert.Equal(t, refused, c.status(put, path+"/status", body{"status": "seen"}))

	rated := c.change(put, path+"/rating", body{"rating": 4})
	require.NotNil(t, rated.Rating)
	assert.Equal(t, 4, *rated.Rating)
	assert.Equal(t, refused, c.status(put, path+"/rating", body{"rating": 6}))
	assert.Nil(t, c.change(del, path+"/rating", nil).Rating)

	assert.Equal(t, gone, c.status(del, path, nil))
	for _, missing := range []string{path, "/titles/none"} {
		assert.Equal(t, unknown, c.status(get, missing, nil))
		assert.Equal(t, unknown, c.status(del, missing, nil))
	}
}

func TestAdd(t *testing.T) {
	c := newClient(t)
	assert.Equal(t, unknown, c.status(post, "/titles",
		body{"type": "movie", "tmdbId": 1, "status": "want"}))
	assert.Equal(t, refused, c.status(post, "/titles",
		body{"type": "book", "tmdbId": 1, "status": "want"}))

	longAgo := c.change(post, "/titles", body{
		"type": "movie", "tmdbId": matrix, "status": "watched", "unknownDate": true,
	})
	require.Len(t, longAgo.Watches, 1)
	assert.Nil(t, longAgo.Watches[0].At)
}

func TestWatches(t *testing.T) {
	c := newClient(t)
	movie := "/titles/" + c.add("movie", matrix, "want").ID
	series := "/titles/" + c.add("series", breakingBad, "want").ID

	for _, path := range []string{movie, series + "/seasons/1"} {
		watches := func(d movieshttp.Detail) []movieshttp.Watch {
			if len(d.Seasons) > 0 {
				return d.Seasons[1].Watches
			}
			return d.Watches
		}
		at := func(d movieshttp.Detail) string {
			return watches(d)[0].At.Format(time.DateOnly)
		}
		added := c.change(post, path+"/watches", body{"day": "2026-01-02"})
		require.Len(t, watches(added), 1)
		assert.Equal(t, "2026-01-02", at(added))

		added = c.change(post, path+"/watches", body{})
		require.Len(t, watches(added), 2)

		edited := c.change(put, path+"/watches/0", body{"day": "2026-01-03"})
		assert.Equal(t, "2026-01-03", at(edited))
		assert.Equal(t, refused, c.status(put, path+"/watches/9", body{}))
		assert.Equal(t, refused, c.status(del, path+"/watches/9", nil))

		assert.Len(t, watches(c.change(del, path+"/watches/0", nil)), 1)
	}

	// A series has its watches per season.
	assert.Equal(t, refused, c.status(post, series+"/watches", body{}))
	assert.Equal(t, unknown, c.status(post, series+"/seasons/9/watches", body{}))
}

func TestSeasons(t *testing.T) {
	c := newClient(t)
	path := "/titles/" + c.add("series", breakingBad, "want").ID + "/seasons/"
	ticked := c.change(put, path+"1/watched", body{"watched": true})
	assert.Equal(t, "watching", ticked.Status)
	assert.Len(t, ticked.Seasons[1].Watches, 1)
	assert.True(t, ticked.Seasons[1].Aired)
	assert.False(t, ticked.Seasons[3].Aired)

	assert.Equal(t, "watched",
		c.change(put, path+"2/watched", body{"watched": true}).Status)
	cleared := c.change(put, path+"1/watched", body{"watched": false})
	assert.Empty(t, cleared.Seasons[1].Watches)
}

func TestFamily(t *testing.T) {
	c := newClient(t)
	const family = "?list=family"
	added := c.change(post, "/titles"+family,
		body{"type": "movie", "tmdbId": matrix, "status": "want"})
	assert.Empty(t, c.names(""))
	assert.Equal(t, unknown, c.status(get, "/titles/"+added.ID, nil))

	other := serve(t, partner, nil)
	assert.Equal(t, []string{"The Matrix"}, other.names(family))
	assert.Empty(t, other.names(""))
	assert.Equal(t, gone, other.status(del, "/titles/"+added.ID+family, nil))
	assert.Empty(t, c.names(family))
}

func TestSearch(t *testing.T) {
	c := newClient(t)
	c.add("movie", matrix, "want")
	found := read[[]movieshttp.Found](c, "/search?query=matrix")
	require.Len(t, found, 1)
	require.NotNil(t, found[0].Status)
	assert.Equal(t, "want", *found[0].Status)
	assert.Nil(t, read[[]movieshttp.Found](c, "/search?query=dark")[0].Status)
	assert.Equal(t, refused, c.status(get, "/search", nil))
}

func TestServices(t *testing.T) {
	c := newClient(t)
	mine := func() []string {
		var names []string
		for _, service := range read[[]movieshttp.Service](c, "/services") {
			if service.Mine {
				names = append(names, service.Name)
			}
		}
		return names
	}
	const netflix = "/services/8"
	c.status(del, netflix, nil)
	assert.Empty(t, mine())
	assert.Equal(t, gone, c.status(put, netflix, nil))
	assert.Equal(t, []string{"Netflix"}, mine())
	assert.Equal(t, refused, c.status(put, "/services/0", nil))

	c.add("movie", matrix, "want")
	assert.Equal(t, []string{"The Matrix"}, c.names("?onMyServices=true"))
	assert.Equal(t, gone, c.status(del, netflix, nil))
	assert.Empty(t, c.names("?onMyServices=true"))
}

func TestStats(t *testing.T) {
	c := newClient(t)
	c.add("movie", matrix, "watched")
	stats := read[movieshttp.Stats](c, "/stats")
	assert.Equal(t, 1, stats.MoviesWatched)
	require.Len(t, stats.Months, 12)
	assert.Equal(t, 1, stats.Months[11].Movies)
	assert.Len(t, stats.Ratings, 5)
	assert.Len(t, stats.Genres, 2)
	assert.Equal(t, 0,
		read[movieshttp.Stats](c, "/stats?list=family").MoviesWatched)
}

func TestWithoutTMDB(t *testing.T) {
	newClient(t)
	c := serve(t, me, nil)
	assert.Equal(t, unavailable, c.status(get, "/search?query=matrix", nil))
	assert.Equal(t, unavailable, c.status(get, "/services", nil))
}
