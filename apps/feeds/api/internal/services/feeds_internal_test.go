package services

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/mmcdole/gofeed/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/platform/api/mocks"
)

func TestTitleOrDefault(t *testing.T) {
	cases := []struct {
		name     string
		title    string
		fallback string
		want     string
	}{
		{"non-blank title kept", "Real Title", "fallback", "Real Title"},
		{"empty title uses fallback", "", "fallback", "fallback"},
		{"whitespace-only title uses fallback", "   \t\n", "fallback", "fallback"},
		{"surrounding whitespace trimmed", "  Real Title  ", "fallback", "Real Title"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, titleOrDefault(c.title, c.fallback))
		})
	}
}

// TestBuildItemWhitespaceTitleFallsBackToCanonical: a whitespace-only title
// falls back to the canonical URL.
func TestBuildItemWhitespaceTitleFallsBackToCanonical(t *testing.T) {
	s := NewFeedService(
		slog.Default(), nil, nil, nil, nil, mocks.NewMockWebFetchClient(), "", nil,
		"", nil,
	)
	//nolint:exhaustruct // only title/link/description are relevant here
	item := &gofeed.Item{
		Title:       "   ",
		Link:        "https://example.com/post",
		Description: "some description",
	}
	//nolint:exhaustruct // buildItem only reads ID off the feed
	feed := domain.Feed{ID: uuid.New()}

	built, err := s.buildItem(context.Background(), feed, item, "guid-1", nil)
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/post", built.Title)
}

// TestIsFeedQuiet covers the quiet-feed cadence heuristic.
func TestIsFeedQuiet(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	daysAgo := func(d int) time.Time { return now.Add(-time.Duration(d) * 24 * time.Hour) }

	cases := []struct {
		name  string
		times []time.Time
		want  bool
	}{
		{
			name:  "fewer than 3 items never quiet",
			times: []time.Time{daysAgo(100), daysAgo(50)},
			want:  false,
		},
		{
			name: "regular daily cadence, posted yesterday: not quiet",
			times: []time.Time{
				daysAgo(3), daysAgo(2), daysAgo(1),
			},
			want: false,
		},
		{
			name: "regular daily cadence, silent 10 days: quiet (avg*3 triggers)",
			times: []time.Time{
				daysAgo(13), daysAgo(12), daysAgo(11),
			},
			want: true,
		},
		{
			name: "sparse weekly cadence, 6 days silent: not quiet (avg*3 protects a slow feed)",
			times: []time.Time{
				daysAgo(20), daysAgo(13), daysAgo(6),
			},
			want: false,
		},
		{
			name: "single big gap where the 48h floor (not avg*3) is what triggers",
			times: []time.Time{
				// avg*3 = 3h, below the 48h floor; only the floor catches this.
				now.Add(
					-72 * time.Hour,
				), now.Add(-71 * time.Hour), now.Add(-70 * time.Hour),
			},
			want: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, isFeedQuiet(c.times, now, quietMinGap))
		})
	}
}

type fakeProblemPrefs struct {
	emailPreferencesStore
	enabled bool
	err     error
}

func (f fakeProblemPrefs) ProblemEmailEnabled(context.Context, string) (bool, error) {
	return f.enabled, f.err
}

type fakeMarkFeeds struct {
	feedsStore
	marked  bool
	markErr error
}

func (f *fakeMarkFeeds) MarkNotified(context.Context, uuid.UUID) error {
	f.marked = true
	return f.markErr
}

type fakeProblemMail struct{ sent int }

func (f *fakeProblemMail) Mail(context.Context, string, string, string) error {
	f.sent++
	return nil
}

func newFakeProblemPrefs(enabled bool, err error) *fakeProblemPrefs {
	return &fakeProblemPrefs{enabled: enabled, err: err} //nolint:exhaustruct // fixture
}

func TestNotifyProblem_RespectsPreference(t *testing.T) {
	//nolint:exhaustruct // fixture
	feed := domain.Feed{ID: uuid.New(), UserID: "u1", URL: "https://x.test"}
	cases := []struct {
		name       string
		prefs      *fakeProblemPrefs
		markErr    error
		wantMail   int
		wantMarked bool
	}{
		{
			name:       "disabled sends nothing but marks notified",
			prefs:      newFakeProblemPrefs(false, nil),
			markErr:    nil,
			wantMail:   0,
			wantMarked: true,
		},
		{
			name:       "disabled still logs mark failure",
			prefs:      newFakeProblemPrefs(false, nil),
			markErr:    errors.New("db"),
			wantMail:   0,
			wantMarked: true,
		},
		{
			name:       "preference lookup error sends nothing",
			prefs:      newFakeProblemPrefs(false, errors.New("db")),
			markErr:    nil,
			wantMail:   0,
			wantMarked: false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			//nolint:exhaustruct // fixture
			feeds := &fakeMarkFeeds{markErr: c.markErr}
			//nolint:exhaustruct // fixture
			mail := &fakeProblemMail{}
			s := NewFeedService(
				slog.Default(), nil, feeds, nil, nil, nil, "", mail, "", nil,
			)
			s.emailPrefs = c.prefs
			s.notifyProblem(context.Background(), feed, "failing")
			assert.Equal(t, c.wantMail, mail.sent)
			assert.Equal(t, c.wantMarked, feeds.marked)
		})
	}
}
