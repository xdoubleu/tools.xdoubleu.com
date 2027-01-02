package feeds_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	"tools.xdoubleu.com/common/api/kit/database"
)

func seedFeedItem(t *testing.T, owner, title string) uuid.UUID {
	t.Helper()
	ctx := context.Background()

	var feedID uuid.UUID
	err := feedstest.DB.QueryRow(ctx, `
		INSERT INTO feeds.feeds (id, user_id, url, title, source_type)
		VALUES (gen_random_uuid(), $1, $2, $3, 'rss')
		RETURNING id
	`, owner, "https://example.com/"+title, title+" Feed").Scan(&feedID)
	require.NoError(t, err)

	var itemID uuid.UUID
	err = feedstest.DB.QueryRow(ctx, `
		INSERT INTO feeds.items (feed_id, guid, title, source_url, published_at)
		VALUES ($1, $2, $3, $4, now())
		RETURNING id
	`, feedID, title+"-guid", title, "https://example.com/"+title+"/article").
		Scan(&itemID)
	require.NoError(t, err)

	return itemID
}

// TestGetItemByID_Owner: the caller's own item is returned.
func TestGetItemByID_Owner(t *testing.T) {
	itemID := seedFeedItem(t, feedstest.UserID, "GetItemByID Owner")

	result, err := feedstest.App.GetItemByID(
		context.Background(),
		feedstest.UserID,
		itemID,
	)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, "GetItemByID Owner", result.Title)
}

// TestGetItemByID_OtherUserNotFound: another user's item 404s.
func TestGetItemByID_OtherUserNotFound(t *testing.T) {
	itemID := seedFeedItem(t, "a-different-user", "GetItemByID Foreign")

	_, err := feedstest.App.GetItemByID(context.Background(), feedstest.UserID, itemID)
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
}

// TestGetItemByID_MissingNotFound: a nonexistent item 404s.
func TestGetItemByID_MissingNotFound(t *testing.T) {
	_, err := feedstest.App.GetItemByID(
		context.Background(),
		feedstest.UserID,
		uuid.New(),
	)
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
}
