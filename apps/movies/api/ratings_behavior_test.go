//nolint:exhaustruct // sparse filters
package movies_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
)

func TestSetRating_RatesAndClears(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	e := add(t, c, "movie", 603, "watched")
	assert.Nil(t, e.Rating, "new entries are unrated")

	for _, n := range []int{1, 5} {
		got, err := rate(c, e.ID.String(), stars(n))
		require.NoError(t, err)
		require.NotNil(t, got.Rating)
		assert.Equal(t, n, *got.Rating)
	}
	got := getTitle(t, c, e.ID.String())
	require.NotNil(t, got.Rating)
	assert.Equal(t, 5, *got.Rating)

	cleared, err := rate(c, e.ID.String(), nil)
	require.NoError(t, err)
	assert.Nil(t, cleared.Rating)
}

func TestSetRating_KeptAcrossStatusChanges(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	e := add(t, c, "series", 1396, "watched")
	_, err := rate(c, e.ID.String(), stars(4))
	require.NoError(t, err)

	entry, err := c.svc.SetStatus(
		c.t.Context(), c.owner(false), e.ID, "watching", false,
	)
	require.NoError(t, err)
	require.NotNil(t, entry.Rating)
	assert.Equal(t, 4, *entry.Rating)
}

func TestSetRating_Errors(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	e := add(t, c, "movie", 603, "watched")

	for _, n := range []int{0, 6, -1} {
		_, err := rate(c, e.ID.String(), stars(n))
		requireBadRequest(t, err)
	}
	_, err := rate(c, "x", stars(3))
	requireBadRequest(t, err)

	theirs := newClient(t, otherUserID, fakeTMDB{})
	_, err = rate(theirs, e.ID.String(), stars(3))
	requireNotFound(t, err)
	assert.Nil(t, getTitle(t, c, e.ID.String()).Rating)
}

func TestListBacklog_SortsByRating(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	matrix := add(t, c, "movie", 603, "watched")
	add(t, c, "movie", 129, "want")
	bb := add(t, c, "series", 1396, "watched")
	add(t, c, "movie", 999, "want")
	_, err := rate(c, matrix.ID.String(), stars(3))
	require.NoError(t, err)
	_, err = rate(c, bb.ID.String(), stars(5))
	require.NoError(t, err)

	entries, _ := listEntries(t, c, false, domain.ListFilter{Sort: domain.SortRating})
	titles := make([]string, len(entries))
	for i, e := range entries {
		titles[i] = e.Title.Title
	}
	assert.Equal(t,
		[]string{"Breaking Bad", "The Matrix", "Avatar 5", "Spirited Away"},
		titles,
		"highest first; unrated last, newest added first",
	)
	require.NotNil(t, entries[0].Rating)
	assert.Equal(t, 5, *entries[0].Rating)
	assert.Nil(t, entries[2].Rating)
}
