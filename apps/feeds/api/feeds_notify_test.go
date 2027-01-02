//nolint:exhaustruct // sparse fixtures
package feeds_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	feeds "tools.xdoubleu.com/apps/feeds/api"
	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	"tools.xdoubleu.com/apps/feeds/api/internal/services"
	"tools.xdoubleu.com/common/api/clients/connections"
	"tools.xdoubleu.com/common/api/kit/logging"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
	"tools.xdoubleu.com/common/api/testhelper"
)

// newNotifyTestApp builds a feeds app on testDB with its own webfetch mock and
// mails, and a buffer of FeedService logs.
func newNotifyTestApp(
	t *testing.T,
) (
	*feeds.Feeds,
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

	count := func() int { return len(mail.To(feedstest.UserID)) }
	return app, webFetch, count, mail, &logBuf
}

func createNotifyFeed(
	t *testing.T, app *feeds.Feeds, feedURL string,
) string {
	t.Helper()
	created, _, err := app.Services.Feeds.CreateFeed(
		context.Background(), feedstest.UserID, services.NewFeed{URL: feedURL},
	)
	require.NoError(t, err)
	feedID := created.ID.String()
	feedstest.WaitForFeedImport(t, feedID)
	return feedID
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
	app, webFetch, mails, _, _ := newNotifyTestApp(t)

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

	feedID := createNotifyFeed(t, app, feedURL)
	assert.Equal(t, 0, mails())

	webFetch.Errs[feedURL] = errors.New("simulated fetch failure")
	feedUUID, err := parseID(feedID)
	require.NoError(t, err)

	for i := 0; i < 2; i++ {
		_, refreshErr := app.Services.Feeds.Refresh(
			context.Background(), feedstest.UserID, feedUUID,
		)
		require.Error(t, refreshErr)
	}
	assert.Equal(t, 0, mails(), "no email before the 3rd consecutive failure")

	_, err = app.Services.Feeds.Refresh(
		context.Background(), feedstest.UserID, feedUUID,
	)
	require.Error(t, err)
	assert.Equal(t, 1, mails(), "3rd consecutive failure sends the alert")
	failures, notified := feedConsecutiveFailuresAndNotified(t, feedID)
	assert.Equal(t, 3, failures)
	assert.True(t, notified)

	_, err = app.Services.Feeds.Refresh(
		context.Background(), feedstest.UserID, feedUUID,
	)
	require.Error(t, err)
	assert.Equal(t, 1, mails(), "dedup: no 2nd email while still broken")

	delete(webFetch.Errs, feedURL)
	_, err = app.Services.Feeds.Refresh(
		context.Background(), feedstest.UserID, feedUUID,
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
	app, webFetch, mails, mail, logBuf := newNotifyTestApp(t)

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

	feedID := createNotifyFeed(t, app, feedURL)

	webFetch.Errs[feedURL] = errors.New("simulated fetch failure")
	mail.Fail(feedstest.UserID, feedstest.ErrMail)
	feedUUID, err := parseID(feedID)
	require.NoError(t, err)

	for i := 0; i < 3; i++ {
		_, refreshErr := app.Services.Feeds.Refresh(
			context.Background(), feedstest.UserID, feedUUID,
		)
		require.Error(t, refreshErr)
	}

	assert.Equal(t, 0, mails(), "the failed send is never recorded as sent")
	assert.Contains(t, logBuf.String(), "feed notify: send failed")
	_, notified := feedConsecutiveFailuresAndNotified(t, feedID)
	assert.False(t, notified, "a failed send must not mark the feed as notified")

	mail.Fail(feedstest.UserID, nil)
	_, err = app.Services.Feeds.Refresh(
		context.Background(), feedstest.UserID, feedUUID,
	)
	require.Error(t, err)
	assert.Equal(t, 1, mails(), "the next poll tries again")
	_, notified = feedConsecutiveFailuresAndNotified(t, feedID)
	assert.True(t, notified)
}

// Someone who can't get mail isn't tried again at every poll.
func TestFeedNotify_NobodyToMail(t *testing.T) {
	app, webFetch, _, mail, logBuf := newNotifyTestApp(t)
	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed.xml"
	webFetch.SetBody(feedURL, "application/rss+xml", []byte(feedstest.RssXML(
		"Silent Blog",
		feedstest.RssItem{
			Title: "Post One", Link: base + "/one", GUID: "guid-1",
			Content: feedstest.ItemContent,
		},
	)))
	feedID := createNotifyFeed(t, app, feedURL)
	feedUUID, err := parseID(feedID)
	require.NoError(t, err)
	webFetch.Errs[feedURL] = errors.New("simulated fetch failure")
	mail.Fail(feedstest.UserID, connections.ErrNoMail)
	for range 3 {
		_, err = app.Services.Feeds.Refresh(
			context.Background(), feedstest.UserID, feedUUID,
		)
		require.Error(t, err)
	}
	_, notified := feedConsecutiveFailuresAndNotified(t, feedID)
	assert.True(t, notified)
	assert.NotContains(t, logBuf.String(), "feed notify: send failed")
}

// TestFeedNotify_TurnedOff: a user who turned problem emails off gets none,
// and the feed is marked notified so turning them back on doesn't send a stale one.
func TestFeedNotify_TurnedOff(t *testing.T) {
	app, webFetch, mails, _, _ := newNotifyTestApp(t)
	ctx := context.Background()
	require.NoError(
		t, app.Services.Email.SetProblemEmail(ctx, feedstest.UserID, false),
	)

	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed.xml"
	webFetch.SetBody(feedURL, "application/rss+xml", []byte(feedstest.RssXML(
		"Flaky Blog Quiet",
		feedstest.RssItem{
			Title: "Post One", Link: base + "/one", GUID: "guid-1",
			Content: feedstest.ItemContent,
		},
	)))
	feedID := createNotifyFeed(t, app, feedURL)
	feedUUID, err := parseID(feedID)
	require.NoError(t, err)

	webFetch.Errs[feedURL] = errors.New("simulated fetch failure")
	for range 3 {
		_, err = app.Services.Feeds.Refresh(ctx, feedstest.UserID, feedUUID)
		require.Error(t, err)
	}
	assert.Equal(t, 0, mails(), "no problem email when turned off")
	_, notified := feedConsecutiveFailuresAndNotified(t, feedID)
	assert.True(t, notified)
	// Restore the default so later tests see problem emails on.
	require.NoError(t, app.Services.Email.SetProblemEmail(ctx, feedstest.UserID, true))
}

func parseID(raw string) (uuid.UUID, error) {
	return uuid.Parse(raw)
}
