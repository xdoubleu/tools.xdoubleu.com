package rpc_test

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	feedsv1 "tools.xdoubleu.com/gen/feeds/v1"
	"tools.xdoubleu.com/gen/feeds/v1/feedsv1connect"
)

func dropSuggestionFor(
	t *testing.T,
	client feedsv1connect.FeedServiceClient,
	feedID string,
) *feedsv1.DropSuggestion {
	t.Helper()
	resp, err := client.GetDropSuggestions(
		context.Background(), &feedsv1.GetDropSuggestionsRequest{},
	)
	require.NoError(t, err)
	var out *feedsv1.DropSuggestion
	for _, s := range resp.Suggestions {
		if s.FeedId == feedID {
			require.Nil(t, out, "feed %s suggested twice", feedID)
			out = s
		}
	}
	return out
}

func dismissItems(t *testing.T, client feedsv1connect.FeedServiceClient, ids []string) {
	t.Helper()
	for _, id := range ids {
		_, err := client.RecordItemSignal(context.Background(),
			&feedsv1.RecordItemSignalRequest{
				ItemId: id,
				Kind:   feedsv1.ItemSignalKind_ITEM_SIGNAL_KIND_DISMISSED,
			})
		require.NoError(t, err)
	}
}

func TestDropSuggestions_MostlyDismissed(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	feedID, ids := createCategoryFeed(t, client, 10)
	dismissItems(t, client, ids[:9])

	s := dropSuggestionFor(t, client, feedID)

	require.NotNil(t, s)
	assert.Equal(t, "dismissed", s.Reason)
	assert.Equal(t, "Rules Blog", s.FeedTitle)
	assert.NotEmpty(t, s.FeedUrl)
	assert.Equal(t, int32(10), s.ItemCount)
	assert.Equal(t, int32(9), s.DismissedCount)
}

func TestDropSuggestions_BelowThresholds_None(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	fewFeed, fewIDs := createCategoryFeed(t, client, 9)
	dismissItems(t, client, fewIDs)
	someFeed, someIDs := createCategoryFeed(t, client, 10)
	dismissItems(t, client, someIDs[:8])
	oldFeed, oldIDs := createCategoryFeed(t, client, 10)
	dismissItems(t, client, oldIDs)
	_, err := feedstest.DB.Exec(context.Background(), `
		UPDATE feeds.items SET published_at = now() - interval '91 days'
		WHERE id = $1
	`, oldIDs[0])
	require.NoError(t, err)

	assert.Nil(t, dropSuggestionFor(t, client, fewFeed))
	assert.Nil(t, dropSuggestionFor(t, client, someFeed))
	assert.Nil(t, dropSuggestionFor(t, client, oldFeed))
}

func TestDropSuggestions_FailingFeed(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	feedID, _ := createCategoryFeed(t, client, 1)
	_, err := feedstest.DB.Exec(context.Background(), `
		UPDATE feeds.feeds
		SET consecutive_failures = 72, last_error = 'gone'
		WHERE id = $1
	`, feedID)
	require.NoError(t, err)

	s := dropSuggestionFor(t, client, feedID)

	require.NotNil(t, s)
	assert.Equal(t, "failing", s.Reason)
	assert.Equal(t, int32(72), s.ConsecutiveFailures)
	assert.Equal(t, "gone", s.LastError)

	_, err = feedstest.DB.Exec(context.Background(), `
		UPDATE feeds.feeds SET consecutive_failures = 71 WHERE id = $1
	`, feedID)
	require.NoError(t, err)
	assert.Nil(t, dropSuggestionFor(t, client, feedID))
}

func TestDropSuggestions_FailingWinsOverDismissed(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	feedID, ids := createCategoryFeed(t, client, 10)
	dismissItems(t, client, ids)
	_, err := feedstest.DB.Exec(context.Background(), `
		UPDATE feeds.feeds SET consecutive_failures = 100 WHERE id = $1
	`, feedID)
	require.NoError(t, err)

	s := dropSuggestionFor(t, client, feedID)

	require.NotNil(t, s)
	assert.Equal(t, "failing", s.Reason)
	assert.Equal(t, int32(10), s.DismissedCount)
}

func TestDismissDropSuggestion_HidesItForGood(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	feedID, ids := createCategoryFeed(t, client, 10)
	dismissItems(t, client, ids)
	require.NotNil(t, dropSuggestionFor(t, client, feedID))

	for range 2 {
		_, err := client.DismissDropSuggestion(
			context.Background(),
			&feedsv1.DismissDropSuggestionRequest{FeedId: feedID},
		)
		require.NoError(t, err)
	}

	assert.Nil(t, dropSuggestionFor(t, client, feedID))
	_, err := client.GetFeedStats(context.Background(), &feedsv1.GetFeedStatsRequest{})
	require.NoError(t, err, "the feed itself is untouched")
}

func TestDismissDropSuggestion_Errors(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	cases := map[string]struct {
		feedID string
		code   connect.Code
	}{
		"unknown feed": {uuid.NewString(), connect.CodeNotFound},
		"bad id":       {"nope", connect.CodeInvalidArgument},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := client.DismissDropSuggestion(
				context.Background(),
				&feedsv1.DismissDropSuggestionRequest{FeedId: c.feedID},
			)
			require.Error(t, err)
			var connErr *connect.Error
			require.ErrorAs(t, err, &connErr)
			assert.Equal(t, c.code, connErr.Code())
		})
	}
}
