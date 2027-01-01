//nolint:exhaustruct // sparse fixtures
package feeds_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	"tools.xdoubleu.com/apps/feeds/api/internal/services"
)

func TestListUnhealthyReturnsFeedsFailingToPoll(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	feedURL := base + "/rss.xml"
	feedstest.MockWebFetch.SetBody(
		feedURL,
		"application/rss+xml",
		[]byte(feedstest.RssXML(
			"Health Blog",
			feedstest.RssItem{
				Title:   "Post",
				Link:    base + "/h1",
				GUID:    "h1",
				Content: feedstest.ItemContent,
			},
		)),
	)

	created, _, err := feedstest.App.Services.Feeds.CreateFeed(
		context.Background(), feedstest.UserID,
		services.NewFeed{URL: feedURL},
	)
	require.NoError(t, err)
	feedstest.WaitForFeedImport(t, created.ID.String())

	feedstest.MockWebFetch.Errs[feedURL] = assert.AnError
	_, err = feedstest.App.Services.Feeds.Refresh(
		context.Background(), feedstest.UserID, created.ID,
	)
	require.Error(t, err)

	unhealthy, err := feedstest.App.ListUnhealthy(context.Background())
	require.NoError(t, err)

	var found bool
	for _, feed := range unhealthy {
		if feed.URL == feedURL {
			found = true
			assert.Equal(t, 1, feed.ConsecutiveFailures)
			assert.Contains(t, feed.LastError, assert.AnError.Error())
		}
	}
	assert.True(t, found, "expected %s to be reported unhealthy", feedURL)
}
