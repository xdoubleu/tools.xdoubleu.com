package home

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProto_MapsEveryBlock(t *testing.T) {
	shopping := 3

	got := Proto(&Today{
		Reading: &List[ReadingBook]{Items: []ReadingBook{
			{ID: "b1", Title: "Dune", Authors: []string{"F. Herbert"}, ProgressPercent: 40},
		}},
		Feeds: &TodayFeeds{
			UnreadCount: 2,
			Items:       []FeedItem{{ID: "i1", Title: "Post", FeedTitle: "Blog", URL: "https://e"}},
		},
		Meals:    &List[Meal]{Items: []Meal{{Date: "2026-01-01", Slot: "noon", Name: "Soup"}}},
		Shopping: &shopping,
		Watching: &List[WatchingTitle]{Items: []WatchingTitle{
			{ID: "w1", Title: "Show", HasNewSeason: true},
		}},
		Learning: &List[LearningPath]{Items: []LearningPath{{ID: "p1", Title: "Go"}}},
		Attention: &List[AttentionTask]{Items: []AttentionTask{
			{Ref: "T-1", Title: "Fix", Status: "needs_you"},
		}},
	})

	require.Len(t, got.Reading.Books, 1)
	assert.Equal(t, "Dune", got.Reading.Books[0].Title)
	assert.Equal(t, []string{"F. Herbert"}, got.Reading.Books[0].Authors)
	assert.Equal(t, int32(40), got.Reading.Books[0].ProgressPercent)

	require.NotNil(t, got.Feeds)
	assert.Equal(t, int32(2), got.Feeds.UnreadCount)
	assert.Equal(t, "https://e", got.Feeds.Items[0].Url)

	require.Len(t, got.Meals.Meals, 1)
	assert.Equal(t, "Soup", got.Meals.Meals[0].Name)

	require.NotNil(t, got.Shopping)
	assert.Equal(t, int32(3), got.Shopping.ItemCount)

	require.Len(t, got.Watching.Titles, 1)
	assert.Equal(t, "Show", got.Watching.Titles[0].Title)
	assert.True(t, got.Watching.Titles[0].HasNewSeason)

	require.Len(t, got.Learning.Paths, 1)
	assert.Equal(t, "Go", got.Learning.Paths[0].Title)

	require.Len(t, got.Factory.Tasks, 1)
	assert.Equal(t, "T-1", got.Factory.Tasks[0].Ref)
}

func TestProto_LeavesAMissingBlockUnset(t *testing.T) {
	got := Proto(&Today{})

	assert.Nil(t, got.Reading)
	assert.Nil(t, got.Feeds)
	assert.Nil(t, got.Meals)
	assert.Nil(t, got.Shopping)
	assert.Nil(t, got.Watching)
	assert.Nil(t, got.Learning)
	assert.Nil(t, got.Factory)
}
