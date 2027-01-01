package movies_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
)

// setWatches replaces an entry's own watches; nil is an unknown date.
func setWatches(t *testing.T, entryID string, watches ...*time.Time) {
	t.Helper()
	_, err := testDB.Exec(context.Background(),
		"UPDATE movies.user_titles SET watched_at = $2 WHERE id = $1",
		entryID, watches)
	require.NoError(t, err)
}

// setSeasonWatches replaces a ticked season's watches.
func setSeasonWatches(t *testing.T, entryID string, number int, watches ...*time.Time) {
	t.Helper()
	_, err := testDB.Exec(context.Background(), `
		UPDATE movies.user_seasons SET watched_at = $3
		WHERE user_title_id = $1 AND season_number = $2`,
		entryID, number, watches)
	require.NoError(t, err)
}

func stats(
	t *testing.T,
	c *movieClient,
) *domain.Stats {
	t.Helper()
	got, err := c.svc.Stats(c.t.Context(), c.owner(false))
	require.NoError(t, err)
	return got
}

func TestGetStats_Empty(t *testing.T) {
	got := stats(t, newClient(t, userID, fakeTMDB{}))
	assert.Len(t, got.Months, 12)
	assert.Empty(t, got.Genres)
	assert.Equal(t, [5]int{0, 0, 0, 0, 0}, got.Ratings)
	assert.Zero(t, got.MoviesWatched+got.SeriesWatched+got.SeasonsWatched)
}

func TestGetStats_CountsSeededWatches(t *testing.T) {
	brussels, err := time.LoadLocation("Europe/Brussels")
	require.NoError(t, err)
	now := time.Now().In(brussels)
	thisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, brussels)
	mid := func(monthsAgo int) *time.Time {
		d := thisMonth.AddDate(0, -monthsAgo, 14).Add(12 * time.Hour)
		return &d
	}
	// 00:30 on the 1st in Brussels is still last month in UTC.
	boundary := thisMonth.Add(30 * time.Minute)

	theirs := newClient(t, otherUserID, fakeTMDB{})
	setWatches(t, add(t, theirs, "movie", 129, "watched").ID.String(), mid(0))

	c := newClient(t, userID, fakeTMDB{})
	matrix := add(t, c, "movie", 603, "watched")
	setWatches(t, matrix.ID.String(), mid(0), mid(2), nil, mid(13))
	_, err = rate(c, matrix.ID.String(), stars(5))
	require.NoError(t, err)

	spirited := add(t, c, "movie", 129, "want")
	_, err = rate(c, spirited.ID.String(), stars(3))
	require.NoError(t, err)

	setWatches(t, add(t, c, "movie", 999, "watched").ID.String(), &boundary)

	bb := add(t, c, "series", 1396, "want")
	for _, n := range []int{0, 1, 2} {
		setSeason(t, c, bb.ID.String(), n, true)
	}
	setSeasonWatches(t, bb.ID.String(), 0, mid(0))
	setSeasonWatches(t, bb.ID.String(), 1, mid(0), mid(0))
	setSeasonWatches(t, bb.ID.String(), 2, nil)
	// Ticking every aired season made it watched; it counts as watching.
	watching(t, c, bb.ID.String())

	addWith(t, c, "series", 95396, "watched", false, true)

	got := stats(t, c)
	require.Len(t, got.Months, 12)
	assert.Equal(t, thisMonth.Format("2006-01"), got.Months[11].Month)
	assert.Equal(t, thisMonth.AddDate(0, -11, 0).Format("2006-01"), got.Months[0].Month)
	assert.Equal(
		t,
		2,
		got.Months[11].Movies,
		"a dated watch and the boundary one",
	)
	assert.Equal(
		t,
		2,
		got.Months[11].Seasons,
		"a rewatch counts; specials don't",
	)
	assert.Equal(t, 1, got.Months[9].Movies)
	var movies, seasons int
	for _, m := range got.Months {
		movies += m.Movies
		seasons += m.Seasons
	}
	assert.Equal(t, 3, movies, "undated and 13-month-old watches are left out")
	assert.Equal(t, 2, seasons)

	assert.Equal(t, 2, got.MoviesWatched)
	assert.Equal(t, 1, got.SeriesWatched, "only series whose status is watched")
	assert.Equal(t, 3, got.SeasonsWatched, "ticked seasons, undated included")
	assert.Equal(t, [5]int{0, 0, 1, 0, 1}, got.Ratings)

	genres := make([]string, len(got.Genres))
	for i, g := range got.Genres {
		genres[i] = g.Genre
		assert.Equal(t, 1, g.Count, g.Genre)
	}
	assert.Equal(t, []string{"Action", "Drama", "Science Fiction"}, genres,
		"genres of titles with a watch; the unwatched Animation is left out")
}

func TestGetStats_WatchedSeriesWithoutSeasonWatches(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	e := add(t, c, "series", 95396, "watched")
	_, err := testDB.Exec(context.Background(),
		"DELETE FROM movies.user_seasons WHERE user_title_id = $1", e.ID)
	require.NoError(t, err)

	got := stats(t, c)
	assert.Equal(t, 1, got.SeriesWatched, "status decides series watched")
	assert.Zero(t, got.SeasonsWatched)
}
