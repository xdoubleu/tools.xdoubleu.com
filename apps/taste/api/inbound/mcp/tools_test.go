//nolint:exhaustruct // sparse tool arguments
package mcp_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	taste "tools.xdoubleu.com/apps/taste/api"
	tastemcp "tools.xdoubleu.com/apps/taste/api/inbound/mcp"
	"tools.xdoubleu.com/apps/taste/api/internal/tastetest"
	"tools.xdoubleu.com/common/api/access"
	"tools.xdoubleu.com/common/api/consumption"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/logging"
	"tools.xdoubleu.com/common/api/mcptools"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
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

	var stats tastemcp.GetStatsResponse
	require.NoError(t, u.Call("taste_get_stats", nil, &stats))
	assert.Equal(t, 1, stats.Domains[5].Consumed)

	var events tastemcp.ListEventsResponse
	require.NoError(t, u.Call(
		"taste_list_events", map[string]any{"domain": "podcasts", "limit": 5}, &events,
	))
	require.Len(t, events.Events, 1)
	assert.Equal(t, "Show", events.Events[0].Title)

	var recs tastemcp.ListRecommendationsResponse
	require.NoError(t, u.Call(
		"taste_list_recommendations",
		map[string]any{"domain": "podcasts", "track": "more"}, &recs,
	))
	assert.Empty(t, recs.Recommendations)

	var profile tastemcp.GetProfileResponse
	require.NoError(t, u.Call("taste_get_profile", nil, &profile))
	assert.False(t, profile.Configured)
}

func TestMCPToolsNeedAppAccess(t *testing.T) {
	u := tastetest.NewMCPUser(t, "mcp-taste-denied", false)
	var stats tastemcp.GetStatsResponse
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
	var favs tastemcp.ListFavouriteShowsResponse
	require.NoError(t, mine.Call("taste_list_favourite_shows", nil, &favs))
	require.Len(t, favs.Favourites, 1)
	assert.Equal(t, "Mcp Show", favs.Favourites[0].Title)

	// Another user sees none of it and can't remove it.
	theirs := tastetest.NewMCPUser(t, other, true)
	var theirFavs tastemcp.ListFavouriteShowsResponse
	require.NoError(t, theirs.Call("taste_list_favourite_shows", nil, &theirFavs))
	assert.Empty(t, theirFavs.Favourites)
	var removed tastemcp.RemoveFavouriteShowResponse
	require.Error(t, theirs.Call(
		"taste_remove_favourite_show", map[string]any{"id": uuid.NewString()}, &removed,
	))

	var added tastemcp.AddFavouriteShowResponse
	require.Error(t, mine.Call(
		"taste_add_favourite_show", map[string]any{"itunes_id": 0}, &added,
	))
}

// TestMCPConfiguredProfileAndRecommendations covers the configured profile and
// recommendation mapping with real generated rows.
func TestMCPConfiguredProfileAndRecommendations(t *testing.T) {
	const uid = "mcp-taste-configured-user"
	ctx := context.Background()
	for _, table := range []string{
		"taste.recommendations", "taste.profiles", "taste.preferences",
	} {
		_, err := tastetest.DB.Exec(ctx,
			"DELETE FROM "+table+" WHERE user_id = $1", uid)
		require.NoError(t, err)
	}
	cfg := tastetest.Cfg
	cfg.OpenRouterAPIKey = "test-key"
	a := taste.NewInner(
		ctx, sharedmocks.NewMockedAdminAuthService(uid),
		logging.NewNopLogger(), cfg, tastetest.DB, tastetest.Family,
		tastetest.PickLLM{}, nil, tastetest.PickCatalogs(),
		staticSource{tastetest.Book},
	)
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	a.RegisterMCPTools(mcptools.NewTools(srv, access.Of("taste")))
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			//nolint:exhaustruct // only ID and role matter for the gate
			user := shareddomain.User{ID: uid, Role: shareddomain.RoleAdmin}
			return next(
				context.WithValue(ctx, constants.UserContextKey, user),
				method, req,
			)
		}
	})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := srv.Connect(ctx, serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = serverSession.Close() })
	c := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil)
	session, err := c.Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	call := func(name string, out any) {
		t.Helper()
		res, callErr := session.CallTool(
			ctx,
			//nolint:exhaustruct // name alone suffices
			&mcp.CallToolParams{Name: name},
		)
		require.NoError(t, callErr)
		require.False(t, res.IsError)
		text, ok := res.Content[0].(*mcp.TextContent)
		require.True(t, ok)
		require.NoError(t, json.Unmarshal([]byte(text.Text), out))
	}

	var empty tastemcp.GetProfileResponse
	call("taste_get_profile", &empty)
	assert.True(t, empty.Configured)
	assert.Nil(t, empty.Sections)
	require.NoError(t, a.GenerateProfilesNow(ctx))
	var filled tastemcp.GetProfileResponse
	call("taste_get_profile", &filled)
	require.NotNil(t, filled.Sections)
	assert.NotEmpty(t, filled.Model)

	var recs tastemcp.ListRecommendationsResponse
	call("taste_list_recommendations", &recs)
	require.NotEmpty(t, recs.Recommendations)
	assert.NotEmpty(t, recs.Recommendations[0].Sources)
}
