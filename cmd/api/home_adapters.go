package main

import (
	"context"
	"time"

	books "tools.xdoubleu.com/apps/books/api"
	feeds "tools.xdoubleu.com/apps/feeds/api"
	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	mealplans "tools.xdoubleu.com/apps/mealplans/api"
	movies "tools.xdoubleu.com/apps/movies/api"
	shoppinglist "tools.xdoubleu.com/apps/shoppinglist/api"
	"tools.xdoubleu.com/internal/platform/factory"
	"tools.xdoubleu.com/internal/platform/home"
)

// Adapters from each app's exported Today method to the ports the home
// summary declares. They live here, not in platform/home, so that package
// stays independent of the apps. Each wraps an interface holding the app's
// method, so the conversions are testable without a database.

type currentlyReadingLister interface {
	ListCurrentlyReading(
		ctx context.Context, userID string, limit int,
	) ([]books.ReadingBook, error)
}

type homeReading struct{ lister currentlyReadingLister }

func (a homeReading) ListCurrentlyReading(
	ctx context.Context, userID string, limit int,
) ([]home.ReadingBook, error) {
	list, err := a.lister.ListCurrentlyReading(ctx, userID, limit)
	out := make([]home.ReadingBook, 0, len(list))
	for _, b := range list {
		out = append(out, home.ReadingBook(b))
	}
	return out, err
}

type todayUnreadBuilder interface {
	BuildTodayUnread(
		ctx context.Context, userID string, limit int32,
	) (int, []feeds.TodayItem, error)
}

type homeFeeds struct{ builder todayUnreadBuilder }

func (a homeFeeds) BuildTodayUnread(
	ctx context.Context, userID string, limit int32,
) (int, []home.FeedItem, error) {
	count, items, err := a.builder.BuildTodayUnread(ctx, userID, limit)
	out := make([]home.FeedItem, 0, len(items))
	for _, it := range items {
		out = append(out, home.FeedItem(it))
	}
	return count, out, err
}

type todayMealsLister interface {
	ListTodayMeals(
		ctx context.Context, userID string, today time.Time,
	) ([]mealplans.TodayMeal, error)
}

type homeMeals struct{ lister todayMealsLister }

func (a homeMeals) ListTodayMeals(
	ctx context.Context, userID string, today time.Time,
) ([]home.Meal, error) {
	meals, err := a.lister.ListTodayMeals(ctx, userID, today)
	out := make([]home.Meal, 0, len(meals))
	for _, m := range meals {
		out = append(out, home.Meal(m))
	}
	return out, err
}

type customListCounter interface {
	CountCustomListItems(ctx context.Context, userID string) (int, error)
}

type homeShopping struct{ counter customListCounter }

func (a homeShopping) CountCustomListItems(
	ctx context.Context, userID string,
) (int, error) {
	return a.counter.CountCustomListItems(ctx, userID)
}

type watchingLister interface {
	ListWatching(
		ctx context.Context, userID string, limit int32,
	) ([]movies.WatchingTitle, error)
}

type homeWatching struct{ lister watchingLister }

func (a homeWatching) ListWatching(
	ctx context.Context, userID string, limit int32,
) ([]home.WatchingTitle, error) {
	titles, err := a.lister.ListWatching(ctx, userID, limit)
	out := make([]home.WatchingTitle, 0, len(titles))
	for _, t := range titles {
		out = append(out, home.WatchingTitle(t))
	}
	return out, err
}

type activePathLister interface {
	ListActivePaths(
		ctx context.Context, userID string, limit int32,
	) ([]learningpaths.ActivePath, error)
}

type homeLearning struct{ lister activePathLister }

func (a homeLearning) ListActivePaths(
	ctx context.Context, userID string, limit int32,
) ([]home.LearningPath, error) {
	paths, err := a.lister.ListActivePaths(ctx, userID, limit)
	out := make([]home.LearningPath, 0, len(paths))
	for _, p := range paths {
		out = append(out, home.LearningPath(p))
	}
	return out, err
}

type attentionTaskLister interface {
	ListAttentionTasks(
		ctx context.Context, limit int,
	) ([]factory.AttentionTask, error)
}

type homeAttention struct{ lister attentionTaskLister }

func (a homeAttention) ListAttentionTasks(
	ctx context.Context, limit int,
) ([]home.AttentionTask, error) {
	tasks, err := a.lister.ListAttentionTasks(ctx, limit)
	out := make([]home.AttentionTask, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, home.AttentionTask(t))
	}
	return out, err
}

// homeApps wires the apps the home summary reads.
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
