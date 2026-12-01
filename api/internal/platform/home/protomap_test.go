package home_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/platform/home"
)

func TestProto_MapsEveryBlock(t *testing.T) {
	shopping := 3

	feed := home.FeedItem{ID: "i1", Title: "Post", FeedTitle: "Blog", URL: "e"}

	got := home.Proto(&home.Today{
		Reading: &home.List[home.ReadingBook]{Items: []home.ReadingBook{
			{ID: "b1", Title: "Dune", Authors: []string{"F. Herbert"}, ProgressPercent: 40},
		}},
		Feeds: &home.TodayFeeds{
			UnreadCount: 2,
			Items:       []home.FeedItem{feed},
		},
		Meals: &home.List[home.Meal]{Items: []home.Meal{
			{Date: "2026-01-01", Slot: "noon", Name: "Soup"},
		}},
		Shopping: &shopping,
		Watching: &home.List[home.WatchingTitle]{Items: []home.WatchingTitle{
			{ID: "w1", Title: "Show", HasNewSeason: true},
		}},
		Learning: &home.List[home.LearningPath]{Items: []home.LearningPath{
			{ID: "p1", Title: "Go"},
		}},
		Attention: &home.List[home.AttentionTask]{Items: []home.AttentionTask{
			{Ref: "T-1", Title: "Fix", Status: "needs_you"},
		}},
	})

	require.Len(t, got.Reading.Books, 1)
	assert.Equal(t, "Dune", got.Reading.Books[0].Title)
	assert.Equal(t, []string{"F. Herbert"}, got.Reading.Books[0].Authors)
	assert.Equal(t, int32(40), got.Reading.Books[0].ProgressPercent)

	require.NotNil(t, got.Feeds)
	assert.Equal(t, int32(2), got.Feeds.UnreadCount)
	assert.Equal(t, "e", got.Feeds.Items[0].Url)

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
	got := home.Proto(&home.Today{
		Reading:   nil,
		Feeds:     nil,
		Meals:     nil,
		Shopping:  nil,
		Watching:  nil,
		Learning:  nil,
		Attention: nil,
	})

	assert.Nil(t, got.Reading)
	assert.Nil(t, got.Feeds)
	assert.Nil(t, got.Meals)
	assert.Nil(t, got.Shopping)
	assert.Nil(t, got.Watching)
	assert.Nil(t, got.Learning)
	assert.Nil(t, got.Factory)
}
