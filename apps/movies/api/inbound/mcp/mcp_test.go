//nolint:exhaustruct // sparse tool arguments
package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	moviesmcp "tools.xdoubleu.com/apps/movies/api/inbound/mcp"
	"tools.xdoubleu.com/apps/movies/api/internal/domain"
	"tools.xdoubleu.com/apps/movies/api/internal/services"
	"tools.xdoubleu.com/common/api/access"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/mcptools"
)

// writeTMDB serves one movie and one two-season series.
type writeTMDB struct{}

func (writeTMDB) Search(context.Context, string) ([]services.CatalogTitle, error) {
	return nil, nil
}

func (writeTMDB) ListRegionProviders(
	context.Context,
) ([]services.CatalogRegionProvider, error) {
	return nil, nil
}

func (writeTMDB) GetMovie(_ context.Context, id int64) (*services.CatalogTitle, error) {
	if id != 680 {
		return nil, services.ErrNotInCatalog
	}
	//nolint:exhaustruct // the fields the service reads
	return &services.CatalogTitle{
		MediaType: domain.MediaTypeMovie, TMDBID: 680, Title: "Pulp Fiction",
		Genres: []string{"Crime"},
	}, nil
}

func (writeTMDB) GetSeries(
	_ context.Context,
	id int64,
) (*services.CatalogTitle, error) {
	if id != 70523 {
		return nil, services.ErrNotInCatalog
	}
	aired := time.Date(2017, 12, 1, 0, 0, 0, 0, time.UTC)
	//nolint:exhaustruct // the fields the service reads
	return &services.CatalogTitle{
		MediaType: domain.MediaTypeSeries, TMDBID: 70523, Title: "Dark",
		Genres: []string{"Drama"},
		Seasons: []services.CatalogSeason{
			{Number: 1, Name: "Season 1", AirDate: &aired, EpisodeCount: 10},
			{Number: 2, Name: "Season 2", AirDate: &aired, EpisodeCount: 8},
		},
	}, nil
}

type mcpUser struct {
	t       *testing.T
	session *mcp.ClientSession
}

// newMCPUser serves the app's tools as uid, with an empty solo backlog.
func newMCPUser(t *testing.T, uid string, client services.Catalog) mcpUser {
	t.Helper()
	ctx := context.Background()
	_, err := testDB.Exec(ctx, "DELETE FROM movies.user_titles WHERE user_id = $1", uid)
	require.NoError(t, err)

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	// On the old server people have other IDs than in Movies.
	newApp(uid, client).ToolsFor(func(_ context.Context, id string) (string, error) {
		return strings.TrimPrefix(id, "old-"), nil
	}).RegisterMCPTools(mcptools.NewTools(srv, access.Of("movies")))
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			//nolint:exhaustruct // only ID and AppAccess matter for the gate
			user := shareddomain.User{
				ID: "old-" + uid, Role: shareddomain.RoleUser,
				AppAccess: []string{"movies"}, Groups: []string{"movies"},
			}
			return next(
				context.WithValue(ctx, constants.UserContextKey, user),
				method,
				req,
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
	return mcpUser{t: t, session: session}
}

// call runs the tool, decoding its result into out; a tool error is returned.
func (u mcpUser) call(name string, args map[string]any, out any) error {
	u.t.Helper()
	res, err := u.session.CallTool(
		u.t.Context(), &mcp.CallToolParams{Name: name, Arguments: args},
	)
	require.NoError(u.t, err, name)
	text, ok := res.Content[0].(*mcp.TextContent)
	require.True(u.t, ok)
	if res.IsError {
		return errors.New(text.Text)
	}
	return json.Unmarshal([]byte(text.Text), out)
}

func (u mcpUser) add(args map[string]any) (*moviesmcp.BacklogEntry, error) {
	var resp moviesmcp.AddTitleResponse
	err := u.call("movies_add_title", args, &resp)
	return &resp.Entry, err
}

func (u mcpUser) update(args map[string]any) (*moviesmcp.BacklogEntry, error) {
	var resp moviesmcp.SetStatusResponse
	err := u.call("movies_update_title", args, &resp)
	return &resp.Entry, err
}

func (u mcpUser) backlog(shared bool) []moviesmcp.BacklogEntry {
	u.t.Helper()
	var resp moviesmcp.ListBacklogResponse
	require.NoError(u.t, u.call("movies_list_backlog",
		map[string]any{"limit": 50, "shared": shared}, &resp))
	return resp.Entries
}

func TestMCPReadTools(t *testing.T) {
	u := newMCPUser(t, "mcp-movies-user", nil)

	var list moviesmcp.ListBacklogResponse
	require.NoError(t, u.call("movies_list_backlog",
		map[string]any{"status": "want", "sort": "title", "limit": 5}, &list))
	assert.Empty(t, list.Entries)
	assert.NotNil(t, list.Entries, "arrays encode as [] not null")

	var settings moviesmcp.GetSettingsResponse
	require.NoError(t, u.call("movies_get_settings", map[string]any{}, &settings))
	assert.Empty(t, settings.ProviderIDs)
	assert.NotNil(t, settings.ProviderIDs, "arrays encode as [] not null")

	var search moviesmcp.SearchTitlesResponse
	err := u.call("movies_search_titles", map[string]any{"query": "matrix"}, &search)
	require.ErrorContains(t, err, "TMDB is not configured")

	var title moviesmcp.GetTitleResponse
	err = u.call("movies_get_title", map[string]any{"id": "not-a-uuid"}, &title)
	require.ErrorContains(t, err, "invalid id")
}

func TestMCPAddTitle_DefaultsToWantAndIsIdempotent(t *testing.T) {
	u := newMCPUser(t, "mcp-write-add", writeTMDB{})

	first, err := u.add(map[string]any{"tmdb_id": 680, "media_type": "movie"})
	require.NoError(t, err)
	assert.Equal(t, "Pulp Fiction", first.Title)
	assert.Equal(t, "want", first.Status)

	// Adding again returns the same entry and keeps its status.
	_, err = u.update(map[string]any{"id": first.ID, "status": "watching"})
	require.NoError(t, err)
	again, err := u.add(map[string]any{"tmdb_id": 680, "media_type": "movie"})
	require.NoError(t, err)
	assert.Equal(t, first.ID, again.ID)
	assert.Equal(t, "watching", again.Status)
	assert.Len(t, u.backlog(false), 1)

	// An explicit status changes the existing entry.
	dropped, err := u.add(map[string]any{
		"tmdb_id": 680, "media_type": "movie", "status": "dropped",
	})
	require.NoError(t, err)
	assert.Equal(t, "dropped", dropped.Status)
	assert.Len(t, u.backlog(false), 1)
}

func TestMCPListBacklog_Search(t *testing.T) {
	u := newMCPUser(t, "mcp-list-search", writeTMDB{})
	_, err := u.add(map[string]any{"tmdb_id": 680, "media_type": "movie"})
	require.NoError(t, err)
	_, err = u.add(map[string]any{"tmdb_id": 70523, "media_type": "series"})
	require.NoError(t, err)

	var resp moviesmcp.ListBacklogResponse
	require.NoError(t, u.call("movies_list_backlog",
		map[string]any{"search": "pulp"}, &resp))
	require.Len(t, resp.Entries, 1)
	assert.Equal(t, "Pulp Fiction", resp.Entries[0].Title)
	require.NoError(t, u.call("movies_list_backlog",
		map[string]any{"search": "dark"}, &resp))
	require.Len(t, resp.Entries, 1)
	assert.Equal(t, "Dark", resp.Entries[0].Title)
}

func TestMCPAddTitle_WatchedIsDatedAndCountsInStats(t *testing.T) {
	u := newMCPUser(t, "mcp-write-watched", writeTMDB{})
	today := time.Now().Format(time.DateOnly)

	e, err := u.add(map[string]any{
		"tmdb_id": 680, "media_type": "movie", "status": "watched", "rating": 4,
		"watched_at": today,
	})
	require.NoError(t, err)
	assert.Equal(t, "watched", e.Status)
	require.NotNil(t, e.Rating)
	assert.Equal(t, 4, *e.Rating)
	require.Len(t, e.WatchedAt, 1)
	assert.Contains(t, e.WatchedAt[0], today)

	list := u.backlog(false)
	require.Len(t, list, 1)
	assert.Equal(t, "watched", list[0].Status)

	var stats moviesmcp.GetStatsResponse
	require.NoError(t, u.call("movies_get_stats", map[string]any{}, &stats))
	assert.Equal(t, 1, stats.MoviesWatched)
}

func TestMCPAddTitle_UnknownDate(t *testing.T) {
	u := newMCPUser(t, "mcp-write-unknown", writeTMDB{})

	e, err := u.add(map[string]any{
		"tmdb_id": 680, "media_type": "movie", "status": "watched",
		"unknown_date": true,
	})
	require.NoError(t, err)
	assert.Equal(t, "watched", e.Status)
	require.Len(t, e.WatchedAt, 1)
	assert.Empty(t, e.WatchedAt[0])

	series, err := u.add(map[string]any{"tmdb_id": 70523, "media_type": "series"})
	require.NoError(t, err)
	updated, err := u.update(map[string]any{
		"id": series.ID, "status": "watched", "unknown_date": true,
	})
	require.NoError(t, err)
	assert.Equal(t, "watched", updated.Status)

	var title moviesmcp.GetTitleResponse
	require.NoError(t, u.call("movies_get_title",
		map[string]any{"id": series.ID}, &title))
	require.NotEmpty(t, title.Seasons)
	require.Len(t, title.Seasons[0].WatchedAt, 1)
	assert.Empty(t, title.Seasons[0].WatchedAt[0])
}

func TestMCPAddTitle_Validation(t *testing.T) {
	u := newMCPUser(t, "mcp-write-validation", writeTMDB{})

	cases := map[string]struct {
		args map[string]any
		want string
	}{
		"bad status": {
			map[string]any{"tmdb_id": 680, "media_type": "movie", "status": "seen"},
			"status must be",
		},
		"bad rating": {
			map[string]any{"tmdb_id": 680, "media_type": "movie", "rating": 6},
			"rating must be",
		},
		"bad date": {
			map[string]any{
				"tmdb_id": 680, "media_type": "movie", "status": "watched",
				"watched_at": "yesterday",
			},
			"YYYY-MM-DD",
		},
		"date without watched": {
			map[string]any{
				"tmdb_id": 680, "media_type": "movie", "status": "want",
				"watched_at": "2024-01-02",
			},
			"needs status watched",
		},
		"date on series": {
			map[string]any{
				"tmdb_id": 70523, "media_type": "series", "status": "watched",
				"watched_at": "2024-01-02",
			},
			"watched_at is for movies",
		},
		"unknown date without watched": {
			map[string]any{
				"tmdb_id": 680, "media_type": "movie", "status": "want",
				"unknown_date": true,
			},
			"needs status watched",
		},
		"unknown date and date": {
			map[string]any{
				"tmdb_id": 680, "media_type": "movie", "status": "watched",
				"watched_at": "2024-01-02", "unknown_date": true,
			},
			"can't both",
		},
		"bad media type": {
			map[string]any{"tmdb_id": 680, "media_type": "book"},
			"media_type must be",
		},
		"unknown tmdb id": {
			map[string]any{"tmdb_id": 1, "media_type": "movie"},
			"not found",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := u.add(tc.args)
			require.ErrorContains(t, err, tc.want)
		})
	}
}

func TestMCPUpdateAndRemoveTitle(t *testing.T) {
	u := newMCPUser(t, "mcp-write-update", writeTMDB{})
	added, err := u.add(map[string]any{"tmdb_id": 680, "media_type": "movie"})
	require.NoError(t, err)
	id := added.ID

	e, err := u.update(map[string]any{
		"id": id, "status": "watched", "rating": 5, "watched_at": "2024-03-02",
	})
	require.NoError(t, err)
	assert.Equal(t, "watched", e.Status)
	require.Len(t, e.WatchedAt, 1)
	assert.Contains(t, e.WatchedAt[0], "2024-03-02")

	// Redating edits the latest watch; 0 clears the rating.
	e, err = u.update(map[string]any{"id": id, "rating": 0, "watched_at": "2024-04-05"})
	require.NoError(t, err)
	assert.Nil(t, e.Rating)
	require.Len(t, e.WatchedAt, 1)
	assert.Contains(t, e.WatchedAt[0], "2024-04-05")

	_, err = u.update(map[string]any{"id": id, "status": "nope"})
	require.ErrorContains(t, err, "status must be")
	_, err = u.update(map[string]any{"id": "x"})
	require.ErrorContains(t, err, "invalid id")
	_, err = u.update(map[string]any{"id": id, "season": 1})
	require.ErrorContains(t, err, "go together")
	_, err = u.update(map[string]any{"id": id, "season": 1, "season_watched": true})
	require.ErrorContains(t, err, "only applies to series")

	var removed moviesmcp.RemoveTitleResponse
	require.NoError(
		t,
		u.call("movies_remove_title", map[string]any{"id": id}, &removed),
	)
	assert.Empty(t, u.backlog(false))
	err = u.call("movies_remove_title", map[string]any{"id": id}, &removed)
	require.ErrorContains(t, err, "not found")
}

func TestMCPUpdateTitle_SeriesSeasons(t *testing.T) {
	u := newMCPUser(t, "mcp-write-series", writeTMDB{})
	added, err := u.add(map[string]any{"tmdb_id": 70523, "media_type": "series"})
	require.NoError(t, err)
	id := added.ID

	e, err := u.update(map[string]any{
		"id": id, "season": 1, "season_watched": true, "watched_at": "2024-05-06",
	})
	require.NoError(t, err)
	assert.Equal(t, "watching", e.Status)

	var title moviesmcp.GetTitleResponse
	require.NoError(t, u.call("movies_get_title", map[string]any{"id": id}, &title))
	require.Len(t, title.Seasons, 2)
	assert.True(t, title.Seasons[0].Aired)
	require.Len(t, title.Seasons[0].WatchedAt, 1)
	assert.Contains(t, title.Seasons[0].WatchedAt[0], "2024-05-06")

	// Marking the series watched ticks the remaining aired season.
	e, err = u.update(map[string]any{"id": id, "status": "watched"})
	require.NoError(t, err)
	assert.Equal(t, "watched", e.Status)

	_, err = u.update(map[string]any{
		"id": id, "season": 1, "season_watched": false, "watched_at": "2024-05-06",
	})
	require.ErrorContains(t, err, "needs season_watched true")
}

func TestMCPAddTitle_SharedListIsSeparate(t *testing.T) {
	u := newMCPUser(t, "mcp-write-shared", writeTMDB{})
	for range 2 {
		_, err := u.add(map[string]any{
			"tmdb_id": 680, "media_type": "movie", "shared": true,
		})
		require.NoError(t, err)
	}

	assert.Len(t, u.backlog(true), 1)
	assert.Empty(t, u.backlog(false))
}
