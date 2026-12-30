package services

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/platform/api/push"
)

type fakePush struct {
	sent []push.Notification
	err  error
}

func (f *fakePush) Notify(
	_ context.Context, _ string, n push.Notification,
) (int, error) {
	f.sent = append(f.sent, n)
	return 1, f.err
}

type fakeListFeeds struct {
	feedsStore
}

type dailyPrefs struct{}

func (dailyPrefs) DailyEmailEnabled(context.Context, string) (bool, error) {
	return true, nil
}
func (dailyPrefs) SetDailyEmail(context.Context, string, bool) error {
	return nil
}
func (dailyPrefs) ProblemEmailEnabled(context.Context, string) (bool, error) {
	return true, nil
}
func (dailyPrefs) SetProblemEmail(context.Context, string, bool) error {
	return nil
}
func (dailyPrefs) ListDailyDue(context.Context, time.Time) ([]string, error) {
	return nil, nil
}
func (dailyPrefs) MarkDailySent(context.Context, string, time.Time) error {
	return nil
}

type dailyTop struct{}

func (dailyTop) ListStrongItems(context.Context, string) ([]domain.Item, error) {
	return []domain.Item{{ID: uuid.New(), Title: "T"}}, nil //nolint:exhaustruct // fixture
}

func (fakeListFeeds) List(context.Context, string) ([]domain.Feed, error) {
	return nil, nil
}

func TestNotifyProblemAlsoPushes(t *testing.T) {
	feed := domain.Feed{ //nolint:exhaustruct // fixture
		ID: uuid.New(), UserID: "u1", URL: "https://x.test",
	}
	for name, sendErr := range map[string]error{"ok": nil, "failed": errors.New("down")} {
		t.Run(name, func(t *testing.T) {
			mail := &fakeProblemMail{}              //nolint:exhaustruct // fixture
			pushNotifier := &fakePush{err: sendErr} //nolint:exhaustruct // fixture
			store := &fakeMarkFeeds{}               //nolint:exhaustruct // fixture
			s := NewFeedService(
				slog.Default(), nil, store, nil, nil, nil, "",
				mail, "https://feeds.test", nil,
			)
			s.push = pushNotifier
			s.notifyProblem(context.Background(), feed, "failing")
			require.Len(t, pushNotifier.sent, 1)
			assert.Contains(t, pushNotifier.sent[0].Title, "needs attention")
			assert.Equal(t, "https://feeds.test/manage", pushNotifier.sent[0].URL)
		})
	}
}

func TestDailyEmailAlsoPushes(t *testing.T) {
	for name, sendErr := range map[string]error{"ok": nil, "failed": errors.New("down")} {
		t.Run(name, func(t *testing.T) {
			pushNotifier := &fakePush{err: sendErr} //nolint:exhaustruct // fixture
			store := fakeListFeeds{}                //nolint:exhaustruct // fixture
			svc := NewDailyEmailService(
				slog.Default(), dailyPrefs{}, dailyTop{}, store,
				&fakeProblemMail{}, "https://feeds.test", //nolint:exhaustruct // fixture
			)
			svc.push = pushNotifier
			sent, err := svc.sendOne(context.Background(), "u1")
			require.NoError(t, err)
			assert.True(t, sent)
			require.Len(t, pushNotifier.sent, 1)
			assert.Equal(t, "https://feeds.test", pushNotifier.sent[0].URL)
		})
	}
}
