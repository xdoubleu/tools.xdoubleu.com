package feeds_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	feedsv1 "tools.xdoubleu.com/gen/feeds/v1"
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

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{Url: feedURL},
	)
	require.NoError(t, err)
	feedstest.WaitForFeedImport(t, client, created.Feed.Id)

	feedstest.MockWebFetch.Errs[feedURL] = assert.AnError
	_, err = client.RefreshFeed(
		context.Background(),
		&feedsv1.RefreshFeedRequest{FeedId: created.Feed.Id},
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
