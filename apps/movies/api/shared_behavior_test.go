//nolint:exhaustruct // sparse filters
package movies_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
	"tools.xdoubleu.com/platform/api/consumption"
)

// joinFamily puts the users in one new family and returns its id.
func joinFamily(t *testing.T, users ...string) uuid.UUID {
	t.Helper()
	ctx := t.Context()
	var familyID uuid.UUID
	require.NoError(t, testDB.QueryRow(ctx,
		"INSERT INTO global.families DEFAULT VALUES RETURNING id").Scan(&familyID))
	for _, u := range users {
		_, err := testDB.Exec(
			ctx,
			"DELETE FROM global.family_members WHERE user_id = $1",
			u,
		)
		require.NoError(t, err)
		_, err = testDB.Exec(ctx,
			"INSERT INTO global.family_members (user_id, family_id) VALUES ($1, $2)",
			u, familyID)
		require.NoError(t, err)
	}
	_, err := testDB.Exec(ctx,
		"DELETE FROM movies.user_titles WHERE user_id = $1",
		consumption.SharedSubject(familyID))
	require.NoError(t, err)
	return familyID
}

func TestSharedList_SeparateFromSoloAndSeenByFamily(t *testing.T) {
	const outsider = "movies-test-outsider"
	joinFamily(t, userID, otherUserID)
	joinFamily(t, outsider)
	mine := newClient(t, userID, fakeTMDB{})
	partner := newClient(t, otherUserID, fakeTMDB{})
	stranger := newClient(t, outsider, fakeTMDB{})
	ctx := mine.t.Context()

	solo := add(t, mine, "movie", 603, "want")
	shared := addWith(t, mine, "movie", 603, "watched", true, false)
	assert.NotEqual(t, solo.ID, shared.ID, "a title sits on both lists")
	assert.Equal(t, "want", getTitle(t, mine, solo.ID.String()).Status)

	list := func(c *movieClient, sharedList bool) []domain.Entry {
		entries, _ := listEntries(t, c, sharedList, domain.ListFilter{})
		return entries
	}
	require.Len(t, list(partner, true), 1, "the family sees the shared list")
	assert.Equal(t, shared.ID, list(partner, true)[0].ID)
	assert.Empty(t, list(partner, false), "the solo list stays private")
	assert.Empty(t, list(stranger, true), "other families see nothing")
	assert.Len(t, list(mine, false), 1)

	// The partner edits the shared entry; the solo one is out of reach.
	rated, err := partner.svc.SetRating(
		ctx, partner.owner(true), shared.ID, stars(5),
	)
	require.NoError(t, err)
	require.NotNil(t, rated.Rating)
	assert.Equal(t, 5, *rated.Rating)
	_, err = partner.svc.SetRating(ctx, partner.owner(false), solo.ID, stars(1))
	requireNotFound(t, err)
	_, err = stranger.svc.SetRating(ctx, stranger.owner(true), shared.ID, stars(1))
	requireNotFound(t, err)

	gotStats, err := partner.svc.Stats(ctx, partner.owner(true))
	require.NoError(t, err)
	assert.Equal(t, 1, gotStats.MoviesWatched)
	soloStats, err := mine.svc.Stats(ctx, mine.owner(false))
	require.NoError(t, err)
	assert.Equal(t, 0, soloStats.MoviesWatched)

	require.NoError(t, partner.svc.Remove(ctx, partner.owner(true), shared.ID))
	assert.Empty(t, list(mine, true))
}

func TestSharedList_ConsumptionForTaste(t *testing.T) {
	familyID := joinFamily(t, userID)
	c := newClient(t, userID, fakeTMDB{})
	addWith(t, c, "movie", 603, "watched", true, false)
	subject := consumption.SharedSubject(familyID)
	a := newApp(userID, fakeTMDB{})

	subjects, err := a.ListSharedSubjects(c.t.Context())
	require.NoError(t, err)
	assert.Contains(t, subjects, subject)

	events, err := a.ListConsumption(c.t.Context(), subject)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, "The Matrix", events[0].Title)
	solo, err := a.ListConsumption(c.t.Context(), userID)
	require.NoError(t, err)
	assert.Empty(t, solo, "shared watches never feed the solo profile")
}
