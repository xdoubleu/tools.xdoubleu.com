package http_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	"tools.xdoubleu.com/common/api/access"
	feedsclient "tools.xdoubleu.com/common/api/clients/feeds"
	"tools.xdoubleu.com/common/api/gate"
	"tools.xdoubleu.com/common/api/kit/logging"
)

func appRoutes(t *testing.T) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	feedstest.App.RoutesForApps(gate.New(
		mux, logging.NewNopLogger(), feedstest.App.SignIn(), access.Of("feeds"),
	))
	return mux
}

func TestAppsCanLookUpFeedItemsForSomeone(t *testing.T) {
	server := httptest.NewServer(appRoutes(t))
	defer server.Close()
	client := feedsclient.NewClient(server.URL, "key")
	item := uuid.New()
	_, err := feedstest.DB.Exec(t.Context(), `
		WITH feed AS (
			INSERT INTO feeds.feeds (user_id, url, title, source_type)
			VALUES ('person', 'https://example.com/rss', 'Blog', 'rss')
			RETURNING id
		)
		INSERT INTO feeds.items (id, feed_id, guid, title, source_url, read_at)
		SELECT '`+item.String()+`', id, 'g', 'Post', 'https://example.com/post', now()
		FROM feed`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = feedstest.DB.Exec(
			t.Context(),
			"DELETE FROM feeds.feeds WHERE user_id = 'person'",
		)
	})

	got, err := client.GetItem(t.Context(), "person", item)
	require.NoError(t, err)
	assert.Equal(t, "Post", got.Title)
	assert.True(t, got.Read)
	found, err := client.SearchItems(t.Context(), "person", "post")
	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, item, found[0].ID)
	_, err = client.GetItem(t.Context(), "person", uuid.New())
	require.ErrorIs(t, err, feedsclient.ErrNotFound)
}
