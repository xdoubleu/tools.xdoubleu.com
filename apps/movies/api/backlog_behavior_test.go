//nolint:exhaustruct // sparse filters
package movies_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
	"tools.xdoubleu.com/apps/movies/api/internal/services"
)

func TestAddTitle_WantMovie(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})

	e := add(t, c, "movie", 603, "want")
	assert.Equal(t, "The Matrix", e.Title.Title)
	assert.Equal(t, "movie", e.Title.MediaType)
	assert.Equal(t, "want", e.Status)
	require.NotNil(t, e.Title.ReleaseDate)
	assert.Equal(t, "1999-03-30", e.Title.ReleaseDate.Format(time.DateOnly))
	assert.Equal(t, []string{"Action", "Science Fiction"}, e.Title.Genres)
	require.NotNil(t, e.Title.Runtime)
	assert.Equal(t, 136, *e.Title.Runtime)
	assert.Nil(t, e.Title.SeasonCount)
	assert.Empty(t, e.WatchedAt)
}

func TestAddTitle_WatchedMovieRecordsToday(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})

	e := add(t, c, "movie", 603, "watched")
	require.Len(t, e.WatchedAt, 1)
	watched := *e.WatchedAt[0]
	assert.WithinDuration(t, time.Now(), watched, time.Minute)

	// Re-adding keeps the recorded watch instead of adding another.
	again := add(t, c, "movie", 603, "watched")
	assert.Equal(t, e.ID, again.ID)
	assert.Len(t, again.WatchedAt, 1)
}

func TestAddTitle_WatchedSeriesKeepsWatchesPerSeason(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})

	e := add(t, c, "series", 1396, "watched")
	assert.Equal(t, "watched", e.Status)
	assert.Empty(t, e.WatchedAt)
	require.NotNil(t, e.Title.SeasonCount)
	assert.Equal(t, 4, *e.Title.SeasonCount)
	assert.Nil(t, e.Title.Runtime)
}

func TestAddTitle_UnreleasedHasNoDate(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})

	e := add(t, c, "movie", 999, "want")
	assert.Nil(t, e.Title.ReleaseDate)
}

func TestAddTitle_Errors(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	ctx := context.Background()

	t.Run("bad media type", func(t *testing.T) {
		_, err := c.svc.Add(ctx, c.owner(false), "book", 603, "want", false)
		requireBadRequest(t, err)
	})
	t.Run("bad status", func(t *testing.T) {
		_, err := c.svc.Add(ctx, c.owner(false), "movie", 603, "dropped", false)
		requireBadRequest(t, err)
	})
	t.Run("unknown title", func(t *testing.T) {
		_, err := c.svc.Add(ctx, c.owner(false), "movie", 1, "want", false)
		requireNotFound(t, err)
	})
}

func TestSearchTitles_MarksBacklogStatus(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	add(t, c, "movie", 603, "watched")

	results, err := c.svc.Search(c.t.Context(), c.owner(false), "a")
	require.NoError(t, err)

	byTitle := map[string]domain.SearchResult{}
	for _, r := range results {
		byTitle[r.Title.Title] = r
	}
	require.Contains(t, byTitle, "The Matrix")
	require.NotNil(t, byTitle["The Matrix"].Status)
	assert.Equal(t, "watched", *byTitle["The Matrix"].Status)
	require.Contains(t, byTitle, "Breaking Bad")
	assert.Nil(t, byTitle["Breaking Bad"].Status)
	assert.Equal(t, "series", byTitle["Breaking Bad"].Title.MediaType)
}

func TestSearchTitles_BlankQuery(t *testing.T) {
	c := newClient(t, userID, nil)

	results, err := c.svc.Search(c.t.Context(), c.owner(false), "  ")
	require.NoError(t, err)
	assert.Empty(t, results)
}

func TestNotConfigured(t *testing.T) {
	c := newClient(t, userID, nil)
	ctx := c.t.Context()

	_, err := c.svc.Search(ctx, c.owner(false), "matrix")
	assert.ErrorIs(t, err, services.ErrNotConfigured)

	_, err = c.svc.Add(ctx, c.owner(false), "movie", 603, "want", false)
	assert.ErrorIs(t, err, services.ErrNotConfigured)
}

func TestSetStatus(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	ctx := c.t.Context()
	e := add(t, c, "movie", 129, "want")

	entry, err := c.svc.SetStatus(ctx, c.owner(false), e.ID, "watching", false)
	require.NoError(t, err)
	assert.Equal(t, "watching", entry.Status)
	assert.Empty(t, entry.WatchedAt)

	entry, err = c.svc.SetStatus(ctx, c.owner(false), e.ID, "watched", false)
	require.NoError(t, err)
	assert.Len(t, entry.WatchedAt, 1)

	// Leaving and re-entering watched keeps the single recorded watch.
	for _, s := range []string{"dropped", "watched"} {
		entry, err = c.svc.SetStatus(ctx, c.owner(false), e.ID, s, false)
		require.NoError(t, err)
	}
	assert.Len(t, entry.WatchedAt, 1)

	_, err = c.svc.SetStatus(ctx, c.owner(false), e.ID, "finished", false)
	requireBadRequest(t, err)
}

func TestOtherUsersEntriesAreNotFound(t *testing.T) {
	mine := newClient(t, userID, fakeTMDB{})
	theirs := newClient(t, otherUserID, fakeTMDB{})
	ctx := mine.t.Context()
	e := add(t, mine, "movie", 603, "want")

	_, err := theirs.svc.Get(ctx, theirs.owner(false), e.ID)
	requireNotFound(t, err)

	_, err = theirs.svc.SetStatus(ctx, theirs.owner(false), e.ID, "watched", false)
	requireNotFound(t, err)

	err = theirs.svc.Remove(ctx, theirs.owner(false), e.ID)
	requireNotFound(t, err)

	assert.Empty(t, list(t, theirs, false, domain.ListFilter{}))
}

func TestGetTitle_IncludesOverview(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	e := add(t, c, "series", 1396, "want")

	got := getTitle(t, c, e.ID.String())
	assert.Equal(t, "A teacher turns cook.", got.Title.Overview)
	assert.Equal(t, "Breaking Bad", got.Title.Title)
}

func TestInvalidID(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	ctx := c.t.Context()
	unknown := uuid.NewString()

	_, err := c.svc.Get(ctx, c.owner(false), uuid.MustParse(unknown))
	requireNotFound(t, err)
	_, err = c.svc.SetStatus(ctx, c.owner(false), uuid.MustParse(unknown), "want", false)
	requireNotFound(t, err)
	err = c.svc.Remove(ctx, c.owner(false), uuid.MustParse(unknown))
	requireNotFound(t, err)
}

func TestRemoveTitle(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	e := add(t, c, "movie", 603, "want")

	require.NoError(t, c.svc.Remove(c.t.Context(), c.owner(false), e.ID))
	assert.Empty(t, list(t, c, false, domain.ListFilter{}))
}

func TestListBacklog_FiltersAndSorts(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	add(t, c, "movie", 603, "watched")
	add(t, c, "movie", 129, "want")
	add(t, c, "series", 1396, "want")
	add(t, c, "movie", 999, "want")

	assert.Equal(t,
		[]string{"Avatar 5", "Breaking Bad", "Spirited Away", "The Matrix"},
		list(t, c, false, domain.ListFilter{}),
		"default sort is newest added first",
	)
	assert.Equal(t,
		[]string{"Avatar 5", "Breaking Bad", "Spirited Away", "The Matrix"},
		list(t, c, false, domain.ListFilter{Sort: domain.SortTitle}),
	)
	assert.Equal(t,
		[]string{"Breaking Bad", "Spirited Away", "The Matrix", "Avatar 5"},
		list(t, c, false, domain.ListFilter{Sort: domain.SortRelease}),
		"newest release first, undated last",
	)
	assert.Equal(t,
		[]string{"Avatar 5", "Breaking Bad", "Spirited Away"},
		list(t, c, false, domain.ListFilter{Status: domain.StatusWant}),
	)
	assert.Equal(t,
		[]string{"Breaking Bad"},
		list(t, c, false, domain.ListFilter{MediaType: domain.MediaTypeSeries}),
	)

	entries, more := listEntries(t, c, false, domain.ListFilter{Limit: 2})
	assert.Len(t, entries, 2)
	assert.True(t, more)
}

func TestListBacklog_RejectsUnknownFilters(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	ctx := c.t.Context()

	for _, f := range []domain.ListFilter{
		{Status: "finished"},
		{MediaType: "book"},
		{Sort: "stars"},
		{Offset: -1},
	} {
		_, _, err := c.svc.List(ctx, c.owner(false), f)
		requireBadRequest(t, err)
	}
}
