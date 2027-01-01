package movies_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func season(n int) *int { return &n }

func TestMovieWatchDates_AddEditRemove(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	ctx := c.t.Context()
	e := add(t, c, "movie", 129, "watched")
	require.Len(t, e.WatchedAt, 1)

	added, err := c.svc.AddWatchDate(ctx, c.owner(false), e.ID, nil, date("2020-05-01"))
	require.NoError(t, err)
	assert.Equal(t, "2020-05-01T12:00:00Z", watchStrings(added.WatchedAt)[1])

	edited, err := c.svc.EditWatchDate(ctx, c.owner(false), e.ID, nil, 0, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"", "2020-05-01T12:00:00Z"}, watchStrings(edited.WatchedAt))

	removed, err := c.svc.RemoveWatchDate(ctx, c.owner(false), e.ID, nil, 1)
	require.NoError(t, err)
	assert.Equal(t, []string{""}, watchStrings(removed.WatchedAt))

	removed, err = c.svc.RemoveWatchDate(ctx, c.owner(false), e.ID, nil, 0)
	require.NoError(t, err)
	assert.Empty(t, removed.WatchedAt)
	assert.Equal(t, "watched", removed.Status, "status is left alone")
}

func TestMovieWatched_UnknownDate(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	ctx := c.t.Context()

	added := addWith(t, c, "movie", 603, "watched", false, true)
	assert.Equal(t, []string{""}, watchStrings(added.WatchedAt))

	other := add(t, c, "movie", 129, "want")
	set, err := c.svc.SetStatus(ctx, c.owner(false), other.ID, "watched", true)
	require.NoError(t, err)
	assert.Equal(t, []string{""}, watchStrings(set.WatchedAt))
}

func TestSeasonWatchDates_RewatchAndUntick(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	ctx := c.t.Context()
	e := add(t, c, "series", 1396, "want")
	setSeason(t, c, e.ID.String(), 1, true)

	added, err := c.svc.AddWatchDate(ctx, c.owner(false), e.ID, season(1), nil)
	require.NoError(t, err)
	assert.Len(t, ticks(added.Seasons)[1], 2, "a rewatch")

	edited, err := c.svc.EditWatchDate(
		ctx, c.owner(false), e.ID, season(1), 1, date("2021-02-03"),
	)
	require.NoError(t, err)
	assert.Equal(t, "2021-02-03T12:00:00Z", ticks(edited.Seasons)[1][1])

	for range 2 {
		_, err = c.svc.RemoveWatchDate(ctx, c.owner(false), e.ID, season(1), 0)
		require.NoError(t, err)
	}
	got := getTitle(t, c, e.ID.String())
	assert.Empty(t, ticks(got.Seasons)[1])
	assert.Equal(t, "want", got.Status, "removing the last watch unticks")

	added, err = c.svc.AddWatchDate(ctx, c.owner(false), e.ID, season(2), nil)
	require.NoError(t, err)
	assert.Equal(t, "watching", added.Status, "adding a watch ticks")
}

func TestWatchDates_Errors(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	ctx := c.t.Context()
	movie := add(t, c, "movie", 603, "want")
	series := add(t, c, "series", 1396, "want")

	cases := map[string]struct {
		call func() error
		want string
	}{
		"series watch without a season": {func() error {
			_, err := c.svc.AddWatchDate(ctx, c.owner(false), series.ID, nil, nil)
			return err
		}, "bad"},
		"edit past the end": {func() error {
			_, err := c.svc.EditWatchDate(ctx, c.owner(false), movie.ID, nil, 0, nil)
			return err
		}, "bad"},
		"remove a negative index": {func() error {
			_, err := c.svc.RemoveWatchDate(ctx, c.owner(false), movie.ID, nil, -1)
			return err
		}, "bad"},
		"unknown season": {func() error {
			_, err := c.svc.AddWatchDate(ctx, c.owner(false), series.ID, season(7), nil)
			return err
		}, "notfound"},
		"edit a season past the end": {func() error {
			_, err := c.svc.EditWatchDate(ctx, c.owner(false), series.ID, season(1), 0, nil)
			return err
		}, "bad"},
		"another user's entry": {func() error {
			other := newKeepingClient(t, otherUserID, fakeTMDB{})
			_, err := other.svc.AddWatchDate(ctx, other.owner(false), movie.ID, nil, nil)
			return err
		}, "notfound"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := tc.call()
			if tc.want == "bad" {
				requireBadRequest(t, err)
			} else {
				requireNotFound(t, err)
			}
		})
	}
}
