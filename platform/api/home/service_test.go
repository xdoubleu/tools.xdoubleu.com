package home_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/kit/api/logging"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/home"
)

type fakeSource struct {
	err      error
	gotLimit int
}

func (f *fakeSource) ListCurrentlyReading(
	_ context.Context, _ string, limit int,
) ([]home.ReadingBook, error) {
	f.gotLimit = limit
	return []home.ReadingBook{
		{ID: "b1", Title: "Dune", Authors: nil, ProgressPercent: 40},
	}, f.err
}

func (*fakeSource) BuildTodayUnread(
	context.Context, string, int32,
) (int, []home.FeedItem, error) {
	return 2, []home.FeedItem{{ID: "i1", Title: "Post", FeedTitle: "Blog", URL: "u"}}, nil
}

func (*fakeSource) ListTodayMeals(
	context.Context, string, time.Time,
) ([]home.Meal, error) {
	return []home.Meal{{Date: "2026-01-01", Slot: "noon", Name: "Soup"}}, nil
}

func (*fakeSource) CountCustomListItems(context.Context, string) (int, error) {
	return 4, nil
}

func (*fakeSource) ListWatching(
	context.Context, string, int32,
) ([]home.WatchingTitle, error) {
	return []home.WatchingTitle{{ID: "w1", Title: "Show", HasNewSeason: false}}, nil
}

func (*fakeSource) ListActivePaths(
	context.Context, string, int32,
) ([]home.LearningPath, error) {
	return []home.LearningPath{{ID: "p1", Title: "Go"}}, nil
}

func (*fakeSource) ListAttentionTasks(
	context.Context, int,
) ([]home.AttentionTask, error) {
	return []home.AttentionTask{{Ref: "T-1", Title: "Fix", Status: "needs_you"}}, nil
}

func adminUser() *shareddomain.User {
	return &shareddomain.User{
		ID: "u", Email: "", Role: shareddomain.RoleAdmin,
		AppAccess: []string{
			"books", "feeds", "food", "movies", "learningpaths", "factory",
		},
		WriteAccess: nil, PrincipalID: "", HasMFA: false, DisplayName: "",
		Program: false,
	}
}

func allSources(f *fakeSource) home.Sources {
	return home.Sources{
		Reading: f, Feeds: f, Meals: f, Shopping: f,
		Watching: f, Learning: f, Attention: f,
	}
}

func TestToday_AdminGetsEveryBlock(t *testing.T) {
	f := &fakeSource{err: nil, gotLimit: 0}
	svc := home.NewService(logging.NewNopLogger(), allSources(f))

	got := svc.Get(t.Context(), adminUser())

	require.NotNil(t, got.Reading)
	assert.Equal(t, "Dune", got.Reading.Items[0].Title)
	assert.Equal(t, home.TodayLimit, f.gotLimit)
	require.NotNil(t, got.Feeds)
	assert.Equal(t, 2, got.Feeds.UnreadCount)
	require.NotNil(t, got.Meals)
	assert.Equal(t, "Soup", got.Meals.Items[0].Name)
	require.NotNil(t, got.Shopping)
	assert.Equal(t, 4, *got.Shopping)
	require.NotNil(t, got.Watching)
	require.NotNil(t, got.Learning)
	require.NotNil(t, got.Attention)
}

func TestToday_UserSeesOnlyGrantedApps(t *testing.T) {
	f := &fakeSource{err: nil, gotLimit: 0}
	svc := home.NewService(logging.NewNopLogger(), allSources(f))
	user := adminUser()
	user.Role, user.AppAccess = shareddomain.RoleUser, []string{"movies"}

	got := svc.Get(t.Context(), user)

	assert.NotNil(t, got.Watching)
	assert.Nil(t, got.Reading)
	assert.Nil(t, got.Feeds)
	assert.Nil(t, got.Attention)
}

func TestToday_FailedBlockIsLeftUnset(t *testing.T) {
	f := &fakeSource{err: errors.New("boom"), gotLimit: 0}
	svc := home.NewService(logging.NewNopLogger(), allSources(f))

	got := svc.Get(t.Context(), adminUser())

	assert.Nil(t, got.Reading)
	assert.NotNil(t, got.Feeds)
}

func TestToday_MissingSourceIsSkipped(t *testing.T) {
	svc := home.NewService(logging.NewNopLogger(), home.Sources{
		Reading:   nil,
		Feeds:     nil,
		Meals:     nil,
		Shopping:  nil,
		Watching:  nil,
		Learning:  nil,
		Attention: nil,
	})

	got := svc.Get(t.Context(), adminUser())

	assert.Equal(t, new(home.Today), got)
}

func TestCanUse(t *testing.T) {
	user := adminUser()
	user.Role, user.AppAccess = shareddomain.RoleUser, []string{"movies"}

	assert.True(t, home.CanUse(user, "movies"))
	assert.False(t, home.CanUse(user, "books"))
	assert.True(t, home.CanUse(adminUser(), "books"))
}
