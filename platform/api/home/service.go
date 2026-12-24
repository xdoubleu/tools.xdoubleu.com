// Package home assembles the signed-in home page's Today summary from the
// apps' exported Today methods. It owns no schema and no routes of its own
// beyond the summary RPC.
package home

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"golang.org/x/sync/errgroup"

	shareddomain "tools.xdoubleu.com/platform/api/domain"
)

// Today's list blocks are capped at this many entries.
const TodayLimit = 3

// Today holds one block per app the caller can use; a block is nil when the
// caller lacks access or the app failed to load.
type Today struct {
	Reading   *List[ReadingBook]
	Feeds     *TodayFeeds
	Meals     *List[Meal]
	Shopping  *int
	Watching  *List[WatchingTitle]
	Learning  *List[LearningPath]
	Attention *List[AttentionTask]
}

// List is a block of entries.
type List[T any] struct{ Items []T }

// TodayFeeds is the feeds block.
type TodayFeeds struct {
	UnreadCount int
	Items       []FeedItem
}

// Service assembles the Today summary.
type Service struct {
	logger  *slog.Logger
	sources Sources
	now     func() time.Time
}

// NewService returns a Service over the given sources.
func NewService(logger *slog.Logger, sources Sources) *Service {
	return &Service{logger: logger, sources: sources, now: time.Now}
}

// CanUse reports whether user may use the named app.
func CanUse(user *shareddomain.User, appName string) bool {
	return user.Role == shareddomain.RoleAdmin ||
		slices.Contains(user.AppAccess, appName)
}

type block struct {
	app  string
	load func(ctx context.Context) error
}

// Get loads one block per app user can use, concurrently. A block that fails
// is logged and left unset so one slow or broken app can't blank the page.
func (s *Service) Get(ctx context.Context, user *shareddomain.User) *Today {
	out := new(Today)
	var g errgroup.Group
	for _, b := range s.blocks(user, out, s.now()) {
		if !CanUse(user, b.app) {
			continue
		}
		g.Go(func() error {
			if err := b.load(ctx); err != nil {
				s.logger.ErrorContext(ctx, "today block failed",
					"app", b.app, "userID", user.ID, "error", err)
			}
			return nil
		})
	}
	_ = g.Wait()
	return out
}

// blocks returns the loaders that fill out; each writes its own fields only
// after its data has loaded.
func (s *Service) blocks(
	user *shareddomain.User,
	out *Today,
	now time.Time,
) []block {
	src := s.sources
	var blocks []block
	add := func(app string, present bool, load func(ctx context.Context) error) {
		if present {
			blocks = append(blocks, block{app, load})
		}
	}

	add("books", src.Reading != nil, func(ctx context.Context) error {
		books, err := src.Reading.ListCurrentlyReading(ctx, user.ID, TodayLimit)
		if err == nil {
			out.Reading = &List[ReadingBook]{Items: books}
		}
		return err
	})
	add("feeds", src.Feeds != nil, func(ctx context.Context) error {
		count, items, err := src.Feeds.BuildTodayUnread(ctx, user.ID, TodayLimit)
		if err == nil {
			out.Feeds = &TodayFeeds{UnreadCount: count, Items: items}
		}
		return err
	})
	add("mealplans", src.Meals != nil, func(ctx context.Context) error {
		meals, err := src.Meals.ListTodayMeals(ctx, user.ID, now)
		if err == nil {
			out.Meals = &List[Meal]{Items: meals}
		}
		return err
	})
	add("shoppinglist", src.Shopping != nil, func(ctx context.Context) error {
		n, err := src.Shopping.CountCustomListItems(ctx, user.ID)
		if err == nil {
			out.Shopping = &n
		}
		return err
	})
	add("movies", src.Watching != nil, func(ctx context.Context) error {
		titles, err := src.Watching.ListWatching(ctx, user.ID, TodayLimit)
		if err == nil {
			out.Watching = &List[WatchingTitle]{Items: titles}
		}
		return err
	})
	add("learningpaths", src.Learning != nil, func(ctx context.Context) error {
		paths, err := src.Learning.ListActivePaths(ctx, user.ID, TodayLimit)
		if err == nil {
			out.Learning = &List[LearningPath]{Items: paths}
		}
		return err
	})
	add("factory", src.Attention != nil, func(ctx context.Context) error {
		tasks, err := src.Attention.ListAttentionTasks(ctx, TodayLimit)
		if err == nil {
			out.Attention = &List[AttentionTask]{Items: tasks}
		}
		return err
	})
	return blocks
}
