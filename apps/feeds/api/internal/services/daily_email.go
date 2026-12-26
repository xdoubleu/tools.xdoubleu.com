package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/platform/api/mailer"
	"tools.xdoubleu.com/platform/api/notifications"
)

const (
	// dailyEmailHour is the first UTC hour the email goes out.
	dailyEmailHour = 7
	dayLength      = 24 * time.Hour
)

// DailyEmailService emails each opted-in user their strong unread items (the
// Today card's top 5) once a morning.
type DailyEmailService struct {
	logger        *slog.Logger
	prefs         emailPreferencesStore
	top           topItemsLister
	feeds         feedsStore
	notifications *notifications.Service
	users         userLookup
	webURL        string
}

func NewDailyEmailService(
	logger *slog.Logger,
	prefs emailPreferencesStore,
	top topItemsLister,
	feeds feedsStore,
	notifications *notifications.Service,
	users userLookup,
	webURL string,
) *DailyEmailService {
	return &DailyEmailService{
		logger:        logger,
		prefs:         prefs,
		top:           top,
		feeds:         feeds,
		notifications: notifications,
		users:         users,
		webURL:        webURL,
	}
}

// DailyEmailEnabled reports whether userID receives the daily email.
func (s *DailyEmailService) DailyEmailEnabled(
	ctx context.Context,
	userID string,
) (bool, error) {
	return s.prefs.DailyEmailEnabled(ctx, userID)
}

// SetDailyEmail opts userID in or out of the daily email.
func (s *DailyEmailService) SetDailyEmail(
	ctx context.Context,
	userID string,
	enabled bool,
) error {
	return s.prefs.SetDailyEmail(ctx, userID, enabled)
}

// SendDue queues today's email for every opted-in user not yet handled
// today, from dailyEmailHour UTC on; it returns the number queued. A user
// whose list has no unread item is skipped for the day. A failed user is
// retried on the next run.
func (s *DailyEmailService) SendDue(ctx context.Context, now time.Time) (int, error) {
	now = now.UTC()
	if now.Hour() < dailyEmailHour {
		return 0, nil
	}
	day := now.Truncate(dayLength)

	due, err := s.prefs.ListDailyDue(ctx, day)
	if err != nil {
		return 0, err
	}

	sent := 0
	for _, userID := range due {
		queued, sendErr := s.sendOne(ctx, userID)
		if sendErr != nil {
			s.logger.WarnContext(ctx, "daily email: user failed",
				"userID", userID, "error", sendErr)
			continue
		}
		if markErr := s.prefs.MarkDailySent(ctx, userID, day); markErr != nil {
			s.logger.WarnContext(ctx, "daily email: mark-sent failed",
				"userID", userID, "error", markErr)
			continue
		}
		if queued {
			sent++
		}
	}
	return sent, nil
}

// sendOne queues one user's email; false means there was nothing to send.
func (s *DailyEmailService) sendOne(
	ctx context.Context,
	userID string,
) (bool, error) {
	unread, err := s.top.ListStrongItems(ctx, userID)
	if err != nil {
		return false, err
	}
	if len(unread) == 0 {
		return false, nil
	}

	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return false, err
	}
	feeds, err := s.feeds.List(ctx, userID)
	if err != nil {
		return false, err
	}
	titles := make(map[uuid.UUID]string, len(feeds))
	for _, f := range feeds {
		titles[f.ID] = titleOrDefault(f.Title, f.URL)
	}

	s.notifications.EnqueueTo(
		user.Email,
		fmt.Sprintf("Your top %d feed items today", len(unread)),
		s.dailyBody(unread, titles),
		func(ctx context.Context, sendErr error) error {
			if sendErr != nil && !errors.Is(sendErr, mailer.ErrNotConfigured) {
				s.logger.WarnContext(ctx, "daily email: send failed",
					"userID", userID, "error", sendErr)
			}
			return nil
		},
	)
	return true, nil
}

func (s *DailyEmailService) dailyBody(
	items []domain.Item,
	titles map[uuid.UUID]string,
) string {
	var b strings.Builder
	b.WriteString("Today's top picks:\n\n")
	for _, it := range items {
		fmt.Fprintf(&b, "- %s (%s)\n  %s\n", it.Title, titles[it.FeedID], it.SourceURL)
	}
	fmt.Fprintf(&b, "\nOpen them all: %s/feeds\n", s.webURL)
	b.WriteString("You can turn this email off in the settings there.\n")
	return b.String()
}
