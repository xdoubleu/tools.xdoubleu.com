package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	books "tools.xdoubleu.com/apps/books/api"
	feeds "tools.xdoubleu.com/apps/feeds/api"
	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	mealplans "tools.xdoubleu.com/apps/mealplans/api"
	movies "tools.xdoubleu.com/apps/movies/api"
	"tools.xdoubleu.com/internal/platform/factory"
)

type fakeReading struct {
	err error
}

func (f fakeReading) ListCurrentlyReading(
	_ context.Context, _ string, _ int,
) ([]books.ReadingBook, error) {
	return []books.ReadingBook{
		{ID: "b1", Title: "Dune", Authors: []string{"F. Herbert"}, ProgressPercent: 40},
	}, f.err
}

type fakeFeeds struct {
	err error
}

func (f fakeFeeds) BuildTodayUnread(
	context.Context, string, int32,
) (int, []feeds.TodayItem, error) {
	item := feeds.TodayItem{ID: "i1", Title: "Post", FeedTitle: "Blog", URL: "e"}
	return 2, []feeds.TodayItem{item}, f.err
}

type fakeMeals struct {
	err error
}

func (f fakeMeals) ListTodayMeals(
	context.Context, string, time.Time,
) ([]mealplans.TodayMeal, error) {
	return []mealplans.TodayMeal{{Date: "2026-01-01", Slot: "noon", Name: "Soup"}}, f.err
}

type fakeShopping struct {
	err error
}

func (f fakeShopping) CountCustomListItems(context.Context, string) (int, error) {
	return 4, f.err
}

type fakeWatching struct {
	err error
}

func (f fakeWatching) ListWatching(
	context.Context, string, int32,
) ([]movies.WatchingTitle, error) {
	return []movies.WatchingTitle{{ID: "w1", Title: "Show", HasNewSeason: true}}, f.err
}

type fakeLearning struct {
	err error
}

func (f fakeLearning) ListActivePaths(
	context.Context, string, int32,
) ([]learningpaths.ActivePath, error) {
	return []learningpaths.ActivePath{{ID: "p1", Title: "Go"}}, f.err
}

type fakeAttention struct {
	err error
}

func (f fakeAttention) ListAttentionTasks(
	context.Context, int,
) ([]factory.AttentionTask, error) {
	return []factory.AttentionTask{{Ref: "T-1", Title: "Fix", Status: "needs_you"}}, f.err
}

func TestHomeAdapters_ConvertEachAppType(t *testing.T) {
	ctx := t.Context()

	reading, err := homeReading{fakeReading{err: nil}}.ListCurrentlyReading(ctx, "u", 3)
	require.NoError(t, err)
	require.Len(t, reading, 1)
	assert.Equal(t, "Dune", reading[0].Title)
	assert.Equal(t, 40, reading[0].ProgressPercent)

	count, items, err := homeFeeds{fakeFeeds{err: nil}}.BuildTodayUnread(ctx, "u", 3)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
	require.Len(t, items, 1)
	assert.Equal(t, "Blog", items[0].FeedTitle)

	meals, err := homeMeals{fakeMeals{err: nil}}.ListTodayMeals(ctx, "u", time.Now())
	require.NoError(t, err)
	require.Len(t, meals, 1)
	assert.Equal(t, "Soup", meals[0].Name)

	n, err := homeShopping{fakeShopping{err: nil}}.CountCustomListItems(ctx, "u")
	require.NoError(t, err)
	assert.Equal(t, 4, n)

	watching, err := homeWatching{fakeWatching{err: nil}}.ListWatching(ctx, "u", 3)
	require.NoError(t, err)
	require.Len(t, watching, 1)
	assert.True(t, watching[0].HasNewSeason)

	learning, err := homeLearning{fakeLearning{err: nil}}.ListActivePaths(ctx, "u", 3)
	require.NoError(t, err)
	require.Len(t, learning, 1)
	assert.Equal(t, "Go", learning[0].Title)

	attention, err := homeAttention{fakeAttention{err: nil}}.ListAttentionTasks(ctx, 3)
	require.NoError(t, err)
	require.Len(t, attention, 1)
	assert.Equal(t, "T-1", attention[0].Ref)
}

func TestHomeAdapters_PassErrorsThrough(t *testing.T) {
	ctx := t.Context()
	boom := errors.New("boom")

	_, err := homeReading{fakeReading{err: boom}}.ListCurrentlyReading(ctx, "u", 3)
	assert.ErrorIs(t, err, boom)
	_, _, err = homeFeeds{fakeFeeds{err: boom}}.BuildTodayUnread(ctx, "u", 3)
	assert.ErrorIs(t, err, boom)
	_, err = homeMeals{fakeMeals{err: boom}}.ListTodayMeals(ctx, "u", time.Now())
	assert.ErrorIs(t, err, boom)
	_, err = homeShopping{fakeShopping{err: boom}}.CountCustomListItems(ctx, "u")
	assert.ErrorIs(t, err, boom)
	_, err = homeWatching{fakeWatching{err: boom}}.ListWatching(ctx, "u", 3)
	assert.ErrorIs(t, err, boom)
	_, err = homeLearning{fakeLearning{err: boom}}.ListActivePaths(ctx, "u", 3)
	assert.ErrorIs(t, err, boom)
	_, err = homeAttention{fakeAttention{err: boom}}.ListAttentionTasks(ctx, 3)
	assert.ErrorIs(t, err, boom)
}

// The wiring must hand platform/home a source per block, so a nil entry would
// silently drop a block from the home page.
func TestHomeApps_SourcesCoverEveryBlock(t *testing.T) {
	got := homeApps{
		Books:         nil,
		Feeds:         nil,
		MealPlans:     nil,
		ShoppingList:  nil,
		Movies:        nil,
		LearningPaths: nil,
		Factory:       nil,
	}.sources()

	assert.NotNil(t, got.Reading)
	assert.NotNil(t, got.Feeds)
	assert.NotNil(t, got.Meals)
	assert.NotNil(t, got.Shopping)
	assert.NotNil(t, got.Watching)
	assert.NotNil(t, got.Learning)
	assert.NotNil(t, got.Attention)
}
