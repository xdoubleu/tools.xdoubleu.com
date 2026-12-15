package feeds_test

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	feedsv1 "tools.xdoubleu.com/gen/feeds/v1"
	"tools.xdoubleu.com/gen/feeds/v1/feedsv1connect"
)

func seedExpiryFeed(t *testing.T, expiryDays int) string {
	t.Helper()
	var feedID string
	require.NoError(t, testDB.QueryRow(context.Background(), `
		INSERT INTO feeds.feeds (user_id, url, title, source_type, expiry_days)
		VALUES ($1, $2, 'Expiry feed', 'rss', $3) RETURNING id
	`, userID, uniqueBlogBase()+"/feed.xml", expiryDays).Scan(&feedID))
	return feedID
}

// seedAgedItem inserts an item that arrived age ago; extra is appended to the
// column assignments, e.g. "read_at = now()".
func seedAgedItem(
	t *testing.T,
	feedID, title string,
	age time.Duration,
	extra string,
) string {
	t.Helper()
	var itemID string
	require.NoError(t, testDB.QueryRow(context.Background(), `
		INSERT INTO feeds.items
		    (feed_id, guid, title, source_url, published_at, created_at)
		VALUES ($1, $5, $2, $3, now(), now() - make_interval(secs => $4))
		RETURNING id
	`, feedID, title, "https://example.com/"+title,
		age.Seconds(), uuid.NewString()).Scan(&itemID))
	if extra != "" {
		_, err := testDB.Exec(context.Background(),
			`UPDATE feeds.items SET `+extra+` WHERE id = $1`, itemID)
		require.NoError(t, err)
	}
	return itemID
}

func titlesIn(
	t *testing.T,
	client feedsv1connect.FeedServiceClient,
	feedID string,
	req *feedsv1.ListFeedItemsRequest,
) map[string]*feedsv1.Item {
	t.Helper()
	req.FeedId = &feedID
	req.Limit = 100
	resp, err := client.ListFeedItems(context.Background(), req)
	require.NoError(t, err)
	out := map[string]*feedsv1.Item{}
	for _, item := range resp.Items {
		out[item.Title] = item
	}
	return out
}

const day = 24 * time.Hour

// dismissItemInDB records a dismissed signal for itemID.
func dismissItemInDB(t *testing.T, itemID string) {
	t.Helper()
	_, err := testDB.Exec(context.Background(), `
		INSERT INTO feeds.item_signals (user_id, item_id, feed_id, kind)
		SELECT f.user_id, i.id, i.feed_id, 'dismissed'
		FROM feeds.items i JOIN feeds.feeds f ON f.id = i.feed_id
		WHERE i.id = $1`, itemID)
	require.NoError(t, err)
}

func TestExpireDue_HidesOnlyOldUnreadUnbookmarkedItems(t *testing.T) {
	client := newFeedsClient(t)
	feedID := seedExpiryFeed(t, 7)
	seedAgedItem(t, feedID, "old-unread", 8*day, "")
	seedAgedItem(t, feedID, "fresh-unread", 1*day, "")
	seedAgedItem(t, feedID, "old-read", 8*day, "read_at = now()")
	seedAgedItem(t, feedID, "old-bookmarked", 8*day, "bookmarked = true")
	dismissItemInDB(t, seedAgedItem(t, feedID, "old-dismissed", 8*day, ""))
	seedAgedItem(t, feedID, "old-restored", 8*day, "restored_at = now()")

	expired, err := testApp.Services.Feeds.ExpireDue(context.Background())
	require.NoError(t, err)
	assert.GreaterOrEqual(t, expired, int64(1))

	inbox := titlesIn(t, client, feedID, &feedsv1.ListFeedItemsRequest{})
	assert.NotContains(t, inbox, "old-unread")
	for _, kept := range []string{
		"fresh-unread", "old-read", "old-bookmarked", "old-restored",
	} {
		assert.Contains(t, inbox, kept)
	}

	hidden := titlesIn(t, client, feedID,
		&feedsv1.ListFeedItemsRequest{ExpiredOnly: proto.Bool(true)})
	require.Len(t, hidden, 1)
	assert.NotEmpty(t, hidden["old-unread"].ExpiredAt)
}

func TestExpireDue_FeedThatNeverExpiresKeepsItems(t *testing.T) {
	client := newFeedsClient(t)
	feedID := seedExpiryFeed(t, 0)
	seedAgedItem(t, feedID, "ancient", 400*day, "")

	_, err := testApp.Services.Feeds.ExpireDue(context.Background())
	require.NoError(t, err)

	assert.Contains(t, titlesIn(t, client, feedID, &feedsv1.ListFeedItemsRequest{}),
		"ancient")
}

func TestRestoreFeedItem_ExpiredReturnsUnreadAndNeverExpiresAgain(t *testing.T) {
	client := newFeedsClient(t)
	feedID := seedExpiryFeed(t, 7)
	itemID := seedAgedItem(t, feedID, "old-unread", 8*day, "")
	_, err := testApp.Services.Feeds.ExpireDue(context.Background())
	require.NoError(t, err)

	restored := restoreItem(t, client, itemID)
	assert.Empty(t, restored.ExpiredAt)
	assert.NotEmpty(t, restored.RestoredAt)
	assert.Empty(t, restored.ReadAt)
	assert.Empty(t, restored.ExpiresAt)

	_, err = testApp.Services.Feeds.ExpireDue(context.Background())
	require.NoError(t, err)
	assert.Contains(t, titlesIn(t, client, feedID,
		&feedsv1.ListFeedItemsRequest{}), "old-unread")
	assert.Empty(t, titlesIn(t, client, feedID,
		&feedsv1.ListFeedItemsRequest{ExpiredOnly: proto.Bool(true)}))
}

func TestExpiredItems_OtherUserCannotListOrRestore(t *testing.T) {
	client := newFeedsClient(t)
	var feedID, itemID string
	require.NoError(t, testDB.QueryRow(context.Background(), `
		INSERT INTO feeds.feeds (user_id, url, title, source_type)
		VALUES ($1, $2, 'Foreign', 'rss') RETURNING id
	`, "another-user-"+uuid.NewString(), uniqueBlogBase()+"/feed.xml").Scan(&feedID))
	require.NoError(t, testDB.QueryRow(context.Background(), `
		INSERT INTO feeds.items
		    (feed_id, guid, title, source_url, published_at, expired_at)
		VALUES ($1, 'g', 'Foreign item', 'https://example.com/f', now(), now())
		RETURNING id
	`, feedID).Scan(&itemID))

	assert.Empty(t, titlesIn(t, client, feedID,
		&feedsv1.ListFeedItemsRequest{ExpiredOnly: proto.Bool(true)}))
	_, err := client.RestoreFeedItem(context.Background(),
		&feedsv1.RestoreFeedItemRequest{ItemId: itemID})
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestListFeedItems_ExposesExpiresAtWithinLifetime(t *testing.T) {
	client := newFeedsClient(t)
	feedID := seedExpiryFeed(t, 7)
	seedAgedItem(t, feedID, "fading", 6*day+12*time.Hour, "")
	seedAgedItem(t, feedID, "fading-bookmarked", 6*day+12*time.Hour,
		"bookmarked = true")

	inbox := titlesIn(t, client, feedID, &feedsv1.ListFeedItemsRequest{})
	expires, err := time.Parse(time.RFC3339, inbox["fading"].ExpiresAt)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(12*time.Hour), expires, time.Minute)
	assert.Empty(t, inbox["fading-bookmarked"].ExpiresAt)
}
