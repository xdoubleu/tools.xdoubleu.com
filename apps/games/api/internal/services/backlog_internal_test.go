package services

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
)

func TestBacklogItems(t *testing.T) {
	added := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	//nolint:exhaustruct // only what backlogItems reads
	games := []domain.Game{
		{ID: 1, Name: "Unplayed", Playtime: 0, InCompletionAverage: true},
		{
			ID:                  2,
			Name:                "Bounced",
			Playtime:            bouncedMinutes - 1,
			InCompletionAverage: true,
		},
		{ID: 3, Name: "Played", Playtime: bouncedMinutes, InCompletionAverage: true},
		{ID: 4, Name: "Old id", Playtime: 0, InCompletionAverage: false},
	}
	//nolint:exhaustruct // only what backlogItems reads
	wishlist := []domain.WishlistItem{
		{ID: 5, Name: "Wanted", AddedAt: &added},
		{ID: 6, Name: "Undated"},
	}

	items := backlogItems("games", games, wishlist)

	require.Len(t, items, 4)
	assert.Equal(t, "1", items[0].ItemID)
	assert.Equal(t, "owned, never played", items[0].Reason)
	assert.Equal(t, "2", items[1].ItemID)
	assert.Equal(t, "owned, barely played", items[1].Reason)
	assert.Equal(t, "5", items[2].ItemID)
	assert.Equal(t, "on your wishlist", items[2].Reason)
	assert.Equal(t, added, items[2].AddedAt)
	assert.True(t, items[3].AddedAt.IsZero())
	assert.Equal(t, "games", items[0].App)
}
