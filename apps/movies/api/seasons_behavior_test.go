package movies_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
)

// ticks maps season number to its watch dates.
func ticks(seasons []domain.Season) map[int][]string {
	out := map[int][]string{}
	for _, s := range seasons {
		out[s.Number] = watchStrings(s.WatchedAt)
	}
	return out
}

func setSeason(
	t *testing.T,
	c *movieClient,
	id string,
	number int,
	watched bool,
) *domain.Entry {
	t.Helper()
	entry, err := c.svc.SetSeasonWatched(
		c.t.Context(), c.owner(false), idOf(t, id), number, watched, false,
	)
	require.NoError(t, err)
	return entry
}

func TestGetTitle_ListsSeasons(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	e := add(t, c, "series", 1396, "want")

	got := getTitle(t, c, e.ID.String())
	require.Len(t, got.Seasons, 5)
	assert.Equal(t, 0, got.Seasons[0].Number)
	assert.False(t, got.Seasons[0].HasAired, "undated specials")
	assert.Equal(t, "Season 1", got.Seasons[1].Name)
	require.NotNil(t, got.Seasons[1].AirDate)
	assert.Equal(t, "2008-01-20", got.Seasons[1].AirDate.Format(time.DateOnly))
	assert.Equal(t, 7, got.Seasons[1].EpisodeCount)
	assert.True(t, got.Seasons[1].HasAired)
	assert.False(t, got.Seasons[3].HasAired, "future air date")
	assert.Empty(t, got.Seasons[1].WatchedAt)
}

func TestAddTitle_WatchedSeriesTicksAiredSeasons(t *testing.T) {
	for name, unknown := range map[string]bool{"today": false, "a while ago": true} {
		t.Run(name, func(t *testing.T) {
			c := newClient(t, userID, fakeTMDB{})
			e := addWith(t, c, "series", 1396, "watched", false, unknown)

			got := ticks(getTitle(t, c, e.ID.String()).Seasons)
			assert.Empty(t, got[0], "specials stay unticked")
			assert.Len(t, got[1], 1)
			assert.Len(t, got[2], 1)
			assert.Empty(t, got[3], "unaired")
			assert.Empty(t, got[4], "undated")
			assert.Equal(t, unknown, got[1][0] == "")
		})
	}
}

func TestSetStatus_WatchedSeriesTicksAiredSeasons(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	e := add(t, c, "series", 1396, "want")
	setSeason(t, c, e.ID.String(), 1, true)

	entry, err := c.svc.SetStatus(
		c.t.Context(), c.owner(false), e.ID, "watched", true,
	)
	require.NoError(t, err)
	assert.Equal(t, "watched", entry.Status)

	got := ticks(getTitle(t, c, e.ID.String()).Seasons)
	assert.Len(t, got[1], 1, "already ticked seasons keep their watch")
	assert.NotEqual(t, "", got[1][0])
	assert.Equal(t, []string{""}, got[2])
}

func TestSetSeasonWatched_DrivesSeriesStatus(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	e := add(t, c, "series", 1396, "want")

	assert.Equal(t, "want", setSeason(t, c, e.ID.String(), 0, true).Status,
		"specials don't count")
	assert.Equal(t, "watching", setSeason(t, c, e.ID.String(), 1, true).Status)
	assert.Equal(t, "watched", setSeason(t, c, e.ID.String(), 2, true).Status,
		"every aired season ticked")
	assert.Equal(t, "watching", setSeason(t, c, e.ID.String(), 2, false).Status)

	resp := setSeason(t, c, e.ID.String(), 1, false)
	assert.Equal(t, "want", resp.Status)
	assert.Empty(t, ticks(resp.Seasons)[1])
}

func TestSetSeasonWatched_TickingTwiceKeepsOneWatch(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	e := add(t, c, "series", 1396, "want")
	setSeason(t, c, e.ID.String(), 1, true)

	got := ticks(setSeason(t, c, e.ID.String(), 1, true).Seasons)
	assert.Len(t, got[1], 1)
	watched, err := time.Parse(time.RFC3339, got[1][0])
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now(), watched, time.Minute)
}

func TestSetSeasonWatched_DroppedStaysDropped(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	e := add(t, c, "series", 1396, "want")
	_, err := c.svc.SetStatus(
		c.t.Context(), c.owner(false), e.ID, "dropped", false,
	)
	require.NoError(t, err)

	assert.Equal(t, "dropped", setSeason(t, c, e.ID.String(), 1, true).Status)
}

func TestSetSeasonWatched_UnknownSeasonOrEntry(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	e := add(t, c, "series", 1396, "want")
	ctx := c.t.Context()

	_, err := c.svc.SetSeasonWatched(ctx, c.owner(false), e.ID, 9, true, false)
	requireNotFound(t, err)

	_, err = c.svc.SetSeasonWatched(
		ctx, c.owner(false), uuid.New(), 1, true, false,
	)
	requireNotFound(t, err)
}

// forgetSeasons deletes a series' catalog seasons, as before seasons existed.
func forgetSeasons(t *testing.T, tmdbID int64) {
	t.Helper()
	_, err := testDB.Exec(context.Background(), `
		DELETE FROM movies.seasons s USING movies.titles t
		WHERE s.title_id = t.id AND t.tmdb_id = $1`, tmdbID)
	require.NoError(t, err)
}

func TestGetTitle_LoadsMissingSeasonsOnce(t *testing.T) {
	forgetSeasons(t, 70523)
	old := newClient(t, userID, seasonlessTMDB{fakeTMDB{}})
	e := add(t, old, "series", 70523, "want")
	assert.Empty(t, getTitle(t, old, e.ID.String()).Seasons)

	// No client, or a failing one, leaves the read working without seasons.
	assert.Empty(t, getTitle(t, newKeepingClient(t, userID, nil), e.ID.String()).Seasons)
	down := newKeepingClient(t, userID, downTMDB{fakeTMDB{}})
	assert.Empty(t, getTitle(t, down, e.ID.String()).Seasons)

	got := getTitle(t, newKeepingClient(t, userID, fakeTMDB{}), e.ID.String())
	assert.Len(t, got.Seasons, 2)
}

// A series marked watched before its seasons were stored keeps its status:
// the first season load ticks its aired seasons, dated unknown.
func TestGetTitle_LoadingSeasonsOfAWatchedSeriesTicksThem(t *testing.T) {
	forgetSeasons(t, 136315)
	old := newClient(t, userID, seasonlessTMDB{fakeTMDB{}})
	e := add(t, old, "series", 136315, "watched")

	got := getTitle(t, newKeepingClient(t, userID, fakeTMDB{}), e.ID.String())
	assert.Equal(t, "watched", got.Status)
	assert.Equal(t, []string{""}, ticks(got.Seasons)[1])
	assert.Empty(t, ticks(got.Seasons)[2], "unaired")
}
