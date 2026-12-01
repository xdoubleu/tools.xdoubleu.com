package main

import (
	"context"
	"time"

	"tools.xdoubleu.com/apps/books"
	"tools.xdoubleu.com/apps/feeds"
	"tools.xdoubleu.com/apps/learningpaths"
	"tools.xdoubleu.com/apps/mealplans"
	"tools.xdoubleu.com/apps/movies"
	"tools.xdoubleu.com/apps/shoppinglist"
	"tools.xdoubleu.com/internal/platform/factory"
	"tools.xdoubleu.com/internal/platform/home"
)

// Adapters from each app's exported Today method to the ports the home
// summary declares. They live here, not in platform/home, so that package
// stays independent of the apps.

type homeReading struct{ *books.Books }

func (a homeReading) ListCurrentlyReading(
	ctx context.Context, userID string, limit int,
) ([]home.ReadingBook, error) {
	list, err := a.Books.ListCurrentlyReading(ctx, userID, limit)
	out := make([]home.ReadingBook, 0, len(list))
	for _, b := range list {
		out = append(out, home.ReadingBook(b))
	}
	return out, err
}

type homeFeeds struct{ *feeds.Feeds }

func (a homeFeeds) BuildTodayUnread(
	ctx context.Context, userID string, limit int32,
) (int, []home.FeedItem, error) {
	count, items, err := a.Feeds.BuildTodayUnread(ctx, userID, limit)
	out := make([]home.FeedItem, 0, len(items))
	for _, it := range items {
		out = append(out, home.FeedItem(it))
	}
	return count, out, err
}

type homeMeals struct{ *mealplans.MealPlans }

func (a homeMeals) ListTodayMeals(
	ctx context.Context, userID string, today time.Time,
) ([]home.Meal, error) {
	meals, err := a.MealPlans.ListTodayMeals(ctx, userID, today)
	out := make([]home.Meal, 0, len(meals))
	for _, m := range meals {
		out = append(out, home.Meal(m))
	}
	return out, err
}

type homeShopping struct{ *shoppinglist.ShoppingList }

func (a homeShopping) CountCustomListItems(
	ctx context.Context, userID string,
) (int, error) {
	return a.ShoppingList.CountCustomListItems(ctx, userID)
}

type homeWatching struct{ *movies.Movies }

func (a homeWatching) ListWatching(
	ctx context.Context, userID string, limit int32,
) ([]home.WatchingTitle, error) {
	titles, err := a.Movies.ListWatching(ctx, userID, limit)
	out := make([]home.WatchingTitle, 0, len(titles))
	for _, t := range titles {
		out = append(out, home.WatchingTitle(t))
	}
	return out, err
}

type homeLearning struct{ *learningpaths.LearningPaths }

func (a homeLearning) ListActivePaths(
	ctx context.Context, userID string, limit int32,
) ([]home.LearningPath, error) {
	paths, err := a.LearningPaths.ListActivePaths(ctx, userID, limit)
	out := make([]home.LearningPath, 0, len(paths))
	for _, p := range paths {
		out = append(out, home.LearningPath(p))
	}
	return out, err
}

type homeAttention struct{ *factory.Factory }

func (a homeAttention) ListAttentionTasks(
	ctx context.Context, limit int,
) ([]home.AttentionTask, error) {
	tasks, err := a.Factory.ListAttentionTasks(ctx, limit)
	out := make([]home.AttentionTask, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, home.AttentionTask(t))
	}
	return out, err
}

// homeSources wires the apps the home summary reads.
type homeApps struct {
	Books         *books.Books
	Feeds         *feeds.Feeds
	MealPlans     *mealplans.MealPlans
	ShoppingList  *shoppinglist.ShoppingList
	Movies        *movies.Movies
	LearningPaths *learningpaths.LearningPaths
	Factory       *factory.Factory
}

func (a homeApps) sources() home.Sources {
	return home.Sources{
		Reading:   homeReading{a.Books},
		Feeds:     homeFeeds{a.Feeds},
		Meals:     homeMeals{a.MealPlans},
		Shopping:  homeShopping{a.ShoppingList},
		Watching:  homeWatching{a.Movies},
		Learning:  homeLearning{a.LearningPaths},
		Attention: homeAttention{a.Factory},
	}
}
