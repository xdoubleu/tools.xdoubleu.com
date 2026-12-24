package feeds_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	"tools.xdoubleu.com/apps/internal/domain/consumption"
)

func TestListConsumption(t *testing.T) {
	ctx := context.Background()
	const uid = "feeds-consumption-test-user"
	_, err := feedstest.DB.Exec(ctx, "DELETE FROM feeds.feeds WHERE user_id = $1", uid)
	require.NoError(t, err)

	var feedID string
	require.NoError(t, feedstest.DB.QueryRow(ctx, `
		INSERT INTO feeds.feeds (user_id, url, title, source_type)
		VALUES ($1, 'https://consumption.example/feed', 'Consumption Blog', 'rss')
		RETURNING id`, uid).Scan(&feedID))

	read := time.Date(2026, 5, 2, 10, 0, 0, 0, time.UTC)
	published := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	_, err = feedstest.DB.Exec(ctx, `
		INSERT INTO feeds.items (feed_id, guid, title, published_at, read_at,
		    bookmarked, read_progress_pct, categories, filtered_at)
		VALUES
		    ($1, 'bm', 'Bookmarked', $2, NULL, true, 0, '{Go}', NULL),
		    ($1, 'full', 'Read in full', $2, $3, false, 90, '{}', NULL),
		    ($1, 'skim', 'Skimmed', $2, $3, false, 10, '{}', NULL),
		    ($1, 'dis', 'Dismissed', $2, NULL, false, 0, '{}', NULL),
		    ($1, 'unread', 'Unread', $2, NULL, false, 0, '{}', NULL),
		    ($1, 'filt', 'Filtered', $2, NULL, false, 0, '{}', now())`,
		feedID, published, read)
	require.NoError(t, err)
	_, err = feedstest.DB.Exec(ctx, `
		INSERT INTO feeds.item_signals (user_id, item_id, feed_id, kind)
		SELECT $1, i.id, i.feed_id, 'dismissed'
		FROM feeds.items i WHERE i.feed_id = $2 AND i.guid IN ('dis', 'filt')`,
		uid, feedID)
	require.NoError(t, err)

	events, err := feedstest.App.ListConsumption(ctx, uid)
	require.NoError(t, err)

	got := map[string]consumption.Event{}
	for _, e := range events {
		got[e.Title] = e
	}
	require.Len(t, got, 4)
	assert.Equal(t, consumption.StrongPositive, got["Bookmarked"].Signal)
	assert.Equal(t, []string{"Go"}, got["Bookmarked"].Tags)
	assert.True(t, got["Bookmarked"].At.IsZero())
	assert.Equal(t, "Consumption Blog", got["Bookmarked"].Creator)
	assert.Equal(t, consumption.DomainFeeds, got["Bookmarked"].Domain)
	assert.Equal(t, consumption.Positive, got["Read in full"].Signal)
	assert.True(t, read.Equal(got["Read in full"].At))
	assert.Equal(t, consumption.Neutral, got["Skimmed"].Signal)
	assert.Equal(t, consumption.Negative, got["Dismissed"].Signal)
	assert.Equal(t, "dismissed", got["Dismissed"].Reason)
	assert.True(t, got["Dismissed"].At.IsZero())
}

func TestListConsumption_Error(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := feedstest.App.ListConsumption(ctx, "consumption-error-user")
	assert.Error(t, err)
}
