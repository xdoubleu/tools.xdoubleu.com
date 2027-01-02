package feeds_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	"tools.xdoubleu.com/common/api/access"
	"tools.xdoubleu.com/common/api/clients/consumptionclient"
	"tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/gate"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/logging"
)

type everyoneAllowed struct{}

func (everyoneAllowed) TemplateAccess(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		//nolint:exhaustruct // only the app's name matters
		user := domain.User{ID: "taste", Role: domain.RoleService}
		next(w, r.WithContext(
			context.WithValue(r.Context(), constants.UserContextKey, user),
		))
	}
}

func TestAppsAskFeeds(t *testing.T) {
	ctx := t.Context()
	const uid = "feeds-apps-client-user"
	_, err := feedstest.DB.Exec(ctx, "DELETE FROM feeds.feeds WHERE user_id = $1", uid)
	require.NoError(t, err)
	var feedID string
	require.NoError(t, feedstest.DB.QueryRow(ctx, `
		INSERT INTO feeds.feeds (user_id, url, title, source_type)
		VALUES ($1, 'https://apps.example/feed', 'Apps Blog', 'rss')
		RETURNING id`, uid).Scan(&feedID))
	_, err = feedstest.DB.Exec(ctx, `
		INSERT INTO feeds.items (feed_id, guid, title, published_at, bookmarked)
		VALUES ($1, 'one', 'An item', now(), true)`, feedID)
	require.NoError(t, err)
	feedstest.MockWebFetch.SetHTML("https://apps.example/", "<html></html>")

	mux := http.NewServeMux()
	feedstest.App.RoutesForApps(gate.New(
		mux, logging.NewNopLogger(), everyoneAllowed{}, access.Of("feeds"),
	))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	c := consumptionclient.NewClient("feeds", ts.URL, "key")

	events, err := c.ListConsumption(ctx, uid)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, "An item", events[0].Title)

	match, err := c.FindSource(ctx, uid, "Apps", "https://apps.example/")
	require.NoError(t, err)
	require.NotNil(t, match)
	assert.Equal(t, "https://apps.example/", match.URL)
	assert.True(t, match.Known)
}
