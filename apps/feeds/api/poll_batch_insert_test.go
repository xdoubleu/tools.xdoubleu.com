//nolint:exhaustruct // sparse fixtures
package feeds_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	"tools.xdoubleu.com/apps/feeds/api/internal/services"
)

// A poll with more new items than the per-poll cap stores the capped items
// and marks the overflow seen, all through batched inserts.
func TestPollBatchesCapAndSeenMarkers(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed.xml"

	items := make([]feedstest.RssItem, 0, 25)
	for i := range 25 {
		items = append(items, feedstest.RssItem{
			Title:   fmt.Sprintf("Post %d", i),
			Link:    fmt.Sprintf("%s/p%d", base, i),
			GUID:    fmt.Sprintf("batch-guid-%d", i),
			Content: feedstest.ItemContent,
		})
	}
	feedstest.MockWebFetch.SetBody(
		feedURL,
		"application/rss+xml",
		[]byte(feedstest.RssXML("Batch Blog", items...)),
	)

	created, _, err := feedstest.App.Services.Feeds.CreateFeed(
		context.Background(), feedstest.UserID,
		services.NewFeed{URL: feedURL},
	)
	require.NoError(t, err)
	feedID := created.ID.String()
	waitForSeenRows(t, feedID, 25)

	var skipped int
	require.NoError(t, feedstest.DB.QueryRow(context.Background(), `
		SELECT count(*) FROM feeds.items
		WHERE feed_id = $1 AND ingest_error = 'skipped: over per-poll cap'`,
		feedID).Scan(&skipped))
	assert.Equal(t, 5, skipped)
}

// A row the batch cannot store must not block the rest of the poll.
func TestPollBatchFailureFallsBackToPerRow(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed.xml"

	// Incompressible and over the btree index row limit, so storing it fails.
	var huge strings.Builder
	for i := range 100 {
		sum := sha256.Sum256([]byte(strconv.Itoa(i)))
		huge.WriteString(hex.EncodeToString(sum[:]))
	}
	hugeGUID := huge.String()
	feedstest.MockWebFetch.SetBody(
		feedURL,
		"application/rss+xml",
		[]byte(feedstest.RssXML(
			"Fallback Blog",
			feedstest.RssItem{
				Title:   "Bad",
				Link:    base + "/bad",
				GUID:    hugeGUID,
				Content: feedstest.ItemContent,
			},
			feedstest.RssItem{
				Title:   "Good",
				Link:    base + "/good",
				GUID:    "fallback-good",
				Content: feedstest.ItemContent,
			},
		)),
	)

	created, _, err := feedstest.App.Services.Feeds.CreateFeed(
		context.Background(), feedstest.UserID,
		services.NewFeed{URL: feedURL},
	)
	require.NoError(t, err)
	feedID := created.ID.String()
	waitForSeenRows(t, feedID, 1)

	var n int
	require.NoError(t, feedstest.DB.QueryRow(
		context.Background(),
		"SELECT count(*) FROM feeds.items WHERE feed_id = $1 AND guid = 'fallback-good'",
		feedID,
	).Scan(&n))
	assert.Equal(t, 1, n)
}

// waitForSeenRows waits until the background import stored at least want rows.
func waitForSeenRows(t *testing.T, feedID string, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if feedstest.CountSeenRows(t, feedID) >= want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("feed %s never stored %d rows", feedID, want)
}
