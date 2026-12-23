//nolint:exhaustruct // sparse tool arguments
package mcp_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/internal/domain/consumption"
	"tools.xdoubleu.com/apps/taste/api/internal/tastetest"
	tastev1 "tools.xdoubleu.com/gen/taste/v1"
)

type staticSource []consumption.Event

func (staticSource) GetName() string { return "taste" }

func (s staticSource) ListConsumption(
	context.Context, string,
) ([]consumption.Event, error) {
	return s, nil
}

func TestMCPTools(t *testing.T) {
	u := tastetest.NewMCPUser(t, "mcp-taste-user", true, staticSource{
		//nolint:exhaustruct // only what the tools return
		{Domain: consumption.DomainPodcasts, Title: "Show", At: time.Now(), Signal: 2},
	})

	var stats tastev1.GetStatsResponse
	require.NoError(t, u.Call("taste_get_stats", nil, &stats))
	assert.Equal(t, int32(1), stats.Domains[5].Consumed)

	var events tastev1.ListEventsResponse
	require.NoError(t, u.Call(
		"taste_list_events", map[string]any{"domain": "podcasts", "limit": 5}, &events,
	))
	require.Len(t, events.Events, 1)
	assert.Equal(t, "Show", events.Events[0].Title)

	var recs tastev1.ListRecommendationsResponse
	require.NoError(t, u.Call(
		"taste_list_recommendations",
		map[string]any{"domain": "podcasts", "track": "more"}, &recs,
	))
	assert.Empty(t, recs.Recommendations)

	var profile tastev1.GetProfileResponse
	require.NoError(t, u.Call("taste_get_profile", nil, &profile))
	assert.False(t, profile.Configured)
}

func TestMCPToolsNeedAppAccess(t *testing.T) {
	u := tastetest.NewMCPUser(t, "mcp-taste-denied", false)
	var stats tastev1.GetStatsResponse
	require.Error(t, u.Call("taste_get_stats", nil, &stats))
}

// TestMCPFavouriteShowTools: the show tools are scoped to the caller.
func TestMCPFavouriteShowTools(t *testing.T) {
	const uid, other = "mcp-taste-shows-user", "mcp-taste-shows-other"
	ctx := context.Background()
	clean := func() {
		_, err := tastetest.DB.Exec(ctx,
			"DELETE FROM podcasts.shows WHERE user_id IN ($1, $2)", uid, other)
		require.NoError(t, err)
	}
	clean()
	t.Cleanup(clean)
	_, err := tastetest.DB.Exec(ctx, `
		INSERT INTO podcasts.shows (user_id, itunes_id, title)
		VALUES ($1, 42, 'Mcp Show')`, uid,
	)
	require.NoError(t, err)

	mine := tastetest.NewMCPUser(t, uid, true)
	var favs tastev1.ListFavouriteShowsResponse
	require.NoError(t, mine.Call("taste_list_favourite_shows", nil, &favs))
	require.Len(t, favs.Favourites, 1)
	assert.Equal(t, "Mcp Show", favs.Favourites[0].Title)

	// Another user sees none of it and can't remove it.
	theirs := tastetest.NewMCPUser(t, other, true)
	var theirFavs tastev1.ListFavouriteShowsResponse
	require.NoError(t, theirs.Call("taste_list_favourite_shows", nil, &theirFavs))
	assert.Empty(t, theirFavs.Favourites)
	var removed tastev1.RemoveFavouriteShowResponse
	require.Error(t, theirs.Call(
		"taste_remove_favourite_show", map[string]any{"id": uuid.NewString()}, &removed,
	))

	var added tastev1.AddFavouriteShowResponse
	require.Error(t, mine.Call(
		"taste_add_favourite_show", map[string]any{"itunes_id": 0}, &added,
	))
}
