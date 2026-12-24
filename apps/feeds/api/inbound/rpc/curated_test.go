package rpc_test

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	feedsv1 "tools.xdoubleu.com/gen/feeds/v1"
)

func signal(
	t *testing.T,
	itemID string,
	kind feedsv1.ItemSignalKind,
	n int,
) {
	t.Helper()
	client := feedstest.NewFeedsClient(t)
	for range n {
		_, err := client.RecordItemSignal(context.Background(),
			&feedsv1.RecordItemSignalRequest{
				ItemId: itemID, Kind: kind,
			})
		require.NoError(t, err)
	}
}

func curatedTitles(t *testing.T, feedID string) []*feedsv1.CuratedItem {
	t.Helper()
	resp, err := feedstest.NewFeedsClient(t).ListCuratedFeed(context.Background(),
		&feedsv1.ListCuratedFeedRequest{Limit: 50})
	require.NoError(t, err)
	var out []*feedsv1.CuratedItem
	for _, it := range resp.Items {
		if it.Item.FeedId == feedID {
			out = append(out, it)
		}
	}
	return out
}

func TestRecordItemSignal_RejectsBadInput(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	feedID := seedExpiryFeed(t, 7)
	itemID := feedstest.SeedAgedItem(t, feedID, "sig-bad", day, "")

	_, err := client.RecordItemSignal(context.Background(),
		&feedsv1.RecordItemSignalRequest{ItemId: itemID})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	_, err = client.RecordItemSignal(context.Background(),
		&feedsv1.RecordItemSignalRequest{
			ItemId: "nope", Kind: feedsv1.ItemSignalKind_ITEM_SIGNAL_KIND_OPENED,
		})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	_, err = client.RecordItemSignal(context.Background(),
		&feedsv1.RecordItemSignalRequest{
			ItemId: "8b6a7f55-1c0e-4c53-a1c2-0d6d6a3f2f00",
			Kind:   feedsv1.ItemSignalKind_ITEM_SIGNAL_KIND_OPENED,
		})
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestListCuratedFeed_DismissedLeavesAndSourceLeads(t *testing.T) {
	loved := seedExpiryFeed(t, 7)
	skipped := seedExpiryFeed(t, 7)
	for i := range 4 {
		n := string(rune('a' + i))
		seen := feedstest.SeedAgedItem(t, loved, "seen-"+n, day, "read_at = now()")
		signal(t, seen, feedsv1.ItemSignalKind_ITEM_SIGNAL_KIND_OPENED, 3)
		ign := feedstest.SeedAgedItem(t, skipped, "ign-"+n, day, "read_at = now()")
		signal(t, ign, feedsv1.ItemSignalKind_ITEM_SIGNAL_KIND_DISMISSED, 3)
	}
	good := feedstest.SeedAgedItem(t, loved, "good-new", 0, "")
	bad := feedstest.SeedAgedItem(t, skipped, "bad-new", 0, "")
	gone := feedstest.SeedAgedItem(t, loved, "gone", 0, "")
	signal(t, gone, feedsv1.ItemSignalKind_ITEM_SIGNAL_KIND_DISMISSED, 1)

	l := curatedTitles(t, loved)
	require.Len(t, l, 1)
	assert.Equal(t, good, l[0].Item.Id)
	assert.Equal(t, "Expiry feed", l[0].Source)
	assert.Contains(t, l[0].Why, "often open")

	s := curatedTitles(t, skipped)
	require.Len(t, s, 1)
	assert.Equal(t, bad, s[0].Item.Id)
	assert.Contains(t, s[0].Why, "skip")
}

func TestExpireDue_QuietlyHidesOldItemsFromSkippedFeed(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	feedID := seedExpiryFeed(t, 30)
	for i := range 6 {
		d := feedstest.SeedAgedItem(
			t,
			feedID,
			"d-"+string(rune('a'+i)),
			day,
			"read_at = now()",
		)
		signal(t, d, feedsv1.ItemSignalKind_ITEM_SIGNAL_KIND_DISMISSED, 1)
	}
	feedstest.SeedAgedItem(t, feedID, "stale-skipped", 5*day, "")
	feedstest.SeedAgedItem(t, feedID, "fresh-skipped", day, "")

	_, err := feedstest.App.Services.Feeds.ExpireDue(context.Background())
	require.NoError(t, err)

	inbox := titlesIn(t, client, feedID, &feedsv1.ListFeedItemsRequest{})
	assert.NotContains(t, inbox, "stale-skipped")
	assert.Contains(t, inbox, "fresh-skipped")
}

func TestExpireDue_QuietExpiryIgnoresFeedWithoutLifetime(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	feedID := seedExpiryFeed(t, 0)
	for i := range 6 {
		d := feedstest.SeedAgedItem(
			t,
			feedID,
			"nd-"+string(rune('a'+i)),
			day,
			"read_at = now()",
		)
		signal(t, d, feedsv1.ItemSignalKind_ITEM_SIGNAL_KIND_DISMISSED, 1)
	}
	feedstest.SeedAgedItem(t, feedID, "stale-skipped", 5*day, "")
	feedstest.SeedAgedItem(t, feedID, "fresh-skipped", day, "")

	_, err := feedstest.App.Services.Feeds.ExpireDue(context.Background())
	require.NoError(t, err)

	inbox := titlesIn(t, client, feedID, &feedsv1.ListFeedItemsRequest{})
	assert.NotContains(t, inbox, "stale-skipped")
	assert.Contains(t, inbox, "fresh-skipped")
}

func TestRecordItemSignal_DismissedHidesEverywhere(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	feedID := seedExpiryFeed(t, 7)
	itemID := feedstest.SeedAgedItem(t, feedID, "swiped", day, "")
	feedstest.SeedAgedItem(t, feedID, "kept", day, "")

	signal(t, itemID, feedsv1.ItemSignalKind_ITEM_SIGNAL_KIND_DISMISSED, 1)

	inbox := titlesIn(t, client, feedID, &feedsv1.ListFeedItemsRequest{})
	assert.NotContains(t, inbox, "swiped")
	assert.Contains(t, inbox, "kept")
}

func TestUpdateItem_ReadRecordsReadSignal(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	feedID := seedExpiryFeed(t, 7)
	itemID := feedstest.SeedAgedItem(t, feedID, "to-read", day, "")
	read := true
	_, err := client.UpdateItem(context.Background(),
		&feedsv1.UpdateItemRequest{ItemId: itemID, Read: &read})
	require.NoError(t, err)

	var n int
	require.NoError(t, feedstest.DB.QueryRow(context.Background(),
		`SELECT count(*) FROM feeds.item_signals WHERE item_id = $1 AND kind = 'read'`,
		itemID).Scan(&n))
	assert.Equal(t, 1, n)
}

func TestListCuratedFeed_PagesThroughEveryUnreadItem(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	feedID := seedExpiryFeed(t, 7)
	want := map[string]bool{}
	for i := range 5 {
		want[feedstest.SeedAgedItem(t, feedID, "page-"+string(rune('a'+i)), day, "")] = true
	}

	first, err := client.ListCuratedFeed(context.Background(),
		&feedsv1.ListCuratedFeedRequest{Limit: 2})
	require.NoError(t, err)
	assert.Len(t, first.Items, 2)
	assert.True(t, first.HasMore)

	got := map[string]bool{}
	for offset := int32(0); ; offset += 2 {
		resp, pageErr := client.ListCuratedFeed(context.Background(),
			&feedsv1.ListCuratedFeedRequest{Limit: 2, Offset: offset})
		require.NoError(t, pageErr)
		for _, it := range resp.Items {
			got[it.Item.Id] = true
		}
		if !resp.HasMore {
			break
		}
	}
	for id := range want {
		assert.True(t, got[id], id)
	}

	past, err := client.ListCuratedFeed(context.Background(),
		&feedsv1.ListCuratedFeedRequest{Limit: 2, Offset: 100000})
	require.NoError(t, err)
	assert.Empty(t, past.Items)
	assert.False(t, past.HasMore)
}

func TestBuildTodayUnread_CountDropsDismissed(t *testing.T) {
	feedID := seedExpiryFeed(t, 7)
	itemID := feedstest.SeedAgedItem(t, feedID, "count-me", day, "")
	before, _, err := feedstest.App.BuildTodayUnread(
		context.Background(),
		feedstest.UserID,
		1,
	)
	require.NoError(t, err)

	signal(t, itemID, feedsv1.ItemSignalKind_ITEM_SIGNAL_KIND_DISMISSED, 1)

	after, _, err := feedstest.App.BuildTodayUnread(
		context.Background(),
		feedstest.UserID,
		1,
	)
	require.NoError(t, err)
	assert.Equal(t, before-1, after)
}
