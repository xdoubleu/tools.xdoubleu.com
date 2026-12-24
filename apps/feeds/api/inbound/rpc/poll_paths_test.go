package rpc_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	feedsv1 "tools.xdoubleu.com/gen/feeds/v1"
)

// pollScrapeFeed's error paths, driven through RunPollNow.
func TestPollScrapeFeed_PollPaths(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	indexURL := base + "/blog-poll-paths"
	postURL := base + "/posts/poll-paths-post"
	feedstest.MockWebFetch.SetHTML(
		indexURL,
		blogIndexHTML(postURL, "A poll paths post with a long title"),
	)
	feedstest.MockWebFetch.SetHTML(
		postURL,
		feedstest.ArticlePageHTML("Poll Paths Post"),
	)

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Url:  indexURL,
			Kind: feedsv1.FeedKind_FEED_KIND_SCRAPE,
		},
	)
	require.NoError(t, err)
	feedID := created.Feed.Id
	feedstest.WaitForFeedImport(t, client, feedID)

	// Fetch error: the poll records the failure on the feed and returns.
	feedstest.MockWebFetch.Errs[indexURL] = errors.New("boom")
	require.NoError(t, feedstest.App.RunPollNow(context.Background()))
	feed := waitForFeedLastError(t, feedID)
	assert.Contains(t, *feed.LastError, "boom")

	// Walk error: no post links left, so discovery fails.
	delete(feedstest.MockWebFetch.Errs, indexURL)
	feedstest.MockWebFetch.SetHTML(indexURL, `<!DOCTYPE html><html><body>
		<nav><a href="/">Home</a></nav>
	</body></html>`)
	require.NoError(t, feedstest.App.RunPollNow(context.Background()))
	feed = waitForFeedLastError(t, feedID)
	assert.Contains(t, *feed.LastError, "no post links found on page")

	// NotModified: a 304 on the conditional GET short-circuits the poll.
	feedstest.MockWebFetch.SetNotModified(indexURL)
	require.NoError(t, feedstest.App.RunPollNow(context.Background()))
	assertFeedLastErrorCleared(t, feedID)
}

// waitForFeedLastError waits until feedID reports a LastError.
func waitForFeedLastError(t *testing.T, feedID string) *domain.Feed {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		feeds, err := feedstest.App.Services.Feeds.List(
			context.Background(),
			feedstest.UserID,
		)
		require.NoError(t, err)
		for i := range feeds {
			if feeds[i].ID.String() == feedID &&
				feeds[i].LastError != nil && *feeds[i].LastError != "" {
				return &feeds[i]
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("feed %s never recorded a poll error", feedID)
	return nil
}

func assertFeedLastErrorCleared(t *testing.T, feedID string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		feeds, err := feedstest.App.Services.Feeds.List(
			context.Background(),
			feedstest.UserID,
		)
		require.NoError(t, err)
		for i := range feeds {
			if feeds[i].ID.String() == feedID &&
				(feeds[i].LastError == nil || *feeds[i].LastError == "") {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("feed %s's last error never cleared", feedID)
}
