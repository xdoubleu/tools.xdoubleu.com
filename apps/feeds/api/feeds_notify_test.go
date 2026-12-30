package feeds_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	feeds "tools.xdoubleu.com/apps/feeds/api"
	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	feedsv1 "tools.xdoubleu.com/gen/feeds/v1"
	"tools.xdoubleu.com/gen/feeds/v1/feedsv1connect"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/connections"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/testhelper"
)

// newNotifyTestApp builds a feeds app on testDB with its own webfetch mock and
// mails, and a buffer of FeedService logs.
func newNotifyTestApp(
	t *testing.T,
) (
	feedsv1connect.FeedServiceClient,
	*sharedmocks.MockWebFetchClient,
	func() int,
	*feedstest.Mail,
	*bytes.Buffer,
) {
	t.Helper()

	webFetch, mail := sharedmocks.NewMockWebFetchClient(), &feedstest.Mail{}
	var logBuf bytes.Buffer
	app := feeds.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(feedstest.UserID),
		slog.New(logging.NewBufLogHandler(&logBuf, nil)),
		testhelper.NewTestConfig(),
		feedstest.DB,
		webFetch,
		mail,
	)

	ts := httptest.NewServer(gatetest.BuildMux(app))
	t.Cleanup(ts.Close)
	client := feedsv1connect.NewFeedServiceClient(
		connect.NewClient(
			connecthttp.NewTransport(
				http.DefaultClient,
				ts.URL,
				connecthttp.WithReadMaxBytes(0),
			),
		),
	)
	count := func() int { return len(mail.To(feedstest.UserID)) }
	return client, webFetch, count, mail, &logBuf
}

func feedConsecutiveFailuresAndNotified(
	t *testing.T,
	feedID string,
) (int, bool) {
	t.Helper()
	var failures int
	var notifiedAt *time.Time
	err := feedstest.DB.QueryRow(
		context.Background(),
		"SELECT consecutive_failures, notified_at FROM feeds.feeds WHERE id = $1",
		feedID,
	).Scan(&failures, &notifiedAt)
	require.NoError(t, err)
	return failures, notifiedAt != nil
}

// TestFeedNotify_ErrorThreshold_DedupAndRecovery: no email before 3
// failures, exactly one while broken, marker cleared on recovery.
func TestFeedNotify_ErrorThreshold_DedupAndRecovery(t *testing.T) {
	client, webFetch, mails, _, _ := newNotifyTestApp(t)

	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed.xml"
	webFetch.SetBody(feedURL, "application/rss+xml", []byte(feedstest.RssXML(
		"Flaky Blog",
		feedstest.RssItem{
			Title:   "Post One",
			Link:    base + "/one",
			GUID:    "guid-1",
			Content: feedstest.ItemContent,
		},
	)))

	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{Url: feedURL},
	)
	require.NoError(t, err)
	feedID := created.Feed.Id
	feedstest.WaitForFeedImport(t, client, feedID)
	assert.Equal(t, 0, mails())

	webFetch.Errs[feedURL] = errors.New("simulated fetch failure")

	for i := 0; i < 2; i++ {
		_, refreshErr := client.RefreshFeed(
			context.Background(),
			&feedsv1.RefreshFeedRequest{FeedId: feedID},
		)
		require.Error(t, refreshErr)
	}
	assert.Equal(t, 0, mails(), "no email before the 3rd consecutive failure")

	_, err = client.RefreshFeed(
		context.Background(),
		&feedsv1.RefreshFeedRequest{FeedId: feedID},
	)
	require.Error(t, err)
	assert.Equal(t, 1, mails(), "3rd consecutive failure sends the alert")
	failures, notified := feedConsecutiveFailuresAndNotified(t, feedID)
	assert.Equal(t, 3, failures)
	assert.True(t, notified)

	_, err = client.RefreshFeed(
		context.Background(),
		&feedsv1.RefreshFeedRequest{FeedId: feedID},
	)
	require.Error(t, err)
	assert.Equal(t, 1, mails(), "dedup: no 2nd email while still broken")

	delete(webFetch.Errs, feedURL)
	_, err = client.RefreshFeed(
		context.Background(),
		&feedsv1.RefreshFeedRequest{FeedId: feedID},
	)
	require.NoError(t, err)
	failures, notified = feedConsecutiveFailuresAndNotified(t, feedID)
	assert.Equal(t, 0, failures)
	assert.False(t, notified, "notified marker clears on recovery")
	assert.Equal(t, 1, mails(), "recovery sends no further email")
}

// TestFeedNotify_SendFailure_LoggedAndNotMarkedNotified: a failed send is
// logged and not marked notified, so it retries next poll.
func TestFeedNotify_SendFailure_LoggedAndNotMarkedNotified(t *testing.T) {
	client, webFetch, mails, mail, logBuf := newNotifyTestApp(t)

	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed.xml"
	webFetch.SetBody(feedURL, "application/rss+xml", []byte(feedstest.RssXML(
		"Flaky Blog Two",
		feedstest.RssItem{
			Title:   "Post One",
			Link:    base + "/one",
			GUID:    "guid-1",
			Content: feedstest.ItemContent,
		},
	)))

	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{Url: feedURL},
	)
	require.NoError(t, err)
	feedID := created.Feed.Id
	feedstest.WaitForFeedImport(t, client, feedID)

	webFetch.Errs[feedURL] = errors.New("simulated fetch failure")
	mail.Fail(feedstest.UserID, feedstest.ErrMail)

	for i := 0; i < 3; i++ {
		_, refreshErr := client.RefreshFeed(
			context.Background(),
			&feedsv1.RefreshFeedRequest{FeedId: feedID},
		)
		require.Error(t, refreshErr)
	}

	assert.Equal(t, 0, mails(), "the failed send is never recorded as sent")
	assert.Contains(t, logBuf.String(), "feed notify: send failed")
	_, notified := feedConsecutiveFailuresAndNotified(t, feedID)
	assert.False(t, notified, "a failed send must not mark the feed as notified")

	mail.Fail(feedstest.UserID, nil)
	_, err = client.RefreshFeed(
		context.Background(), &feedsv1.RefreshFeedRequest{FeedId: feedID},
	)
	require.Error(t, err)
	assert.Equal(t, 1, mails(), "the next poll tries again")
	_, notified = feedConsecutiveFailuresAndNotified(t, feedID)
	assert.True(t, notified)
}

// Someone who can't get mail isn't tried again at every poll.
func TestFeedNotify_NobodyToMail(t *testing.T) {
	client, webFetch, _, mail, logBuf := newNotifyTestApp(t)
	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed.xml"
	webFetch.SetBody(feedURL, "application/rss+xml", []byte(feedstest.RssXML(
		"Silent Blog",
		feedstest.RssItem{
			Title: "Post One", Link: base + "/one", GUID: "guid-1",
			Content: feedstest.ItemContent,
		},
	)))
	created, err := client.CreateFeed(
		context.Background(), &feedsv1.CreateFeedRequest{Url: feedURL},
	)
	require.NoError(t, err)
	feedstest.WaitForFeedImport(t, client, created.Feed.Id)
	webFetch.Errs[feedURL] = errors.New("simulated fetch failure")
	mail.Fail(feedstest.UserID, connections.ErrNoMail)
	for range 3 {
		_, err = client.RefreshFeed(
			context.Background(),
			&feedsv1.RefreshFeedRequest{FeedId: created.Feed.Id},
		)
		require.Error(t, err)
	}
	_, notified := feedConsecutiveFailuresAndNotified(t, created.Feed.Id)
	assert.True(t, notified)
	assert.NotContains(t, logBuf.String(), "feed notify: send failed")
}

// TestFeedNotify_TurnedOff: a user who turned problem emails off gets none,
// and the feed is marked notified so turning them back on doesn't send a stale one.
func TestFeedNotify_TurnedOff(t *testing.T) {
	client, webFetch, mails, _, _ := newNotifyTestApp(t)
	ctx := context.Background()
	_, err := client.SetEmailPreferences(ctx,
		&feedsv1.SetEmailPreferencesRequest{DailyEmail: true, ProblemEmail: false})
	require.NoError(t, err)

	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed.xml"
	webFetch.SetBody(feedURL, "application/rss+xml", []byte(feedstest.RssXML(
		"Flaky Blog Quiet",
		feedstest.RssItem{
			Title: "Post One", Link: base + "/one", GUID: "guid-1",
			Content: feedstest.ItemContent,
		},
	)))
	created, err := client.CreateFeed(ctx, &feedsv1.CreateFeedRequest{Url: feedURL})
	require.NoError(t, err)
	feedstest.WaitForFeedImport(t, client, created.Feed.Id)

	webFetch.Errs[feedURL] = errors.New("simulated fetch failure")
	for range 3 {
		_, err = client.RefreshFeed(ctx,
			&feedsv1.RefreshFeedRequest{FeedId: created.Feed.Id})
		require.Error(t, err)
	}
	assert.Equal(t, 0, mails(), "no problem email when turned off")
	_, notified := feedConsecutiveFailuresAndNotified(t, created.Feed.Id)
	assert.True(t, notified)
}
