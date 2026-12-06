package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/internal/models"
	"tools.xdoubleu.com/internal/platform/mailer"
	"tools.xdoubleu.com/internal/platform/notifications"
)

const (
	// DailyEmailItems is how many of today's top items the email lists.
	DailyEmailItems = 5
	// dailyEmailHour is the first UTC hour the email goes out.
	dailyEmailHour = 7
	dayLength      = 24 * time.Hour
)

// DailyEmailService emails each opted-in user the top unread items of their
// "Today's top" list once a morning.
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

// Unsubscribe opts out the user owning an email's unsubscribe token; it
// reports whether the token matched.
func (s *DailyEmailService) Unsubscribe(
	ctx context.Context,
	token string,
) (bool, error) {
	if token == "" {
		return false, nil
	}
	return s.prefs.UnsubscribeByToken(ctx, token)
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
	for _, r := range due {
		queued, sendErr := s.sendOne(ctx, r)
		if sendErr != nil {
			s.logger.WarnContext(ctx, "daily email: user failed",
				"userID", r.UserID, "error", sendErr)
			continue
		}
		if markErr := s.prefs.MarkDailySent(ctx, r.UserID, day); markErr != nil {
			s.logger.WarnContext(ctx, "daily email: mark-sent failed",
				"userID", r.UserID, "error", markErr)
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
	r models.DailyRecipient,
) (bool, error) {
	ranked, err := s.top.ListTopItems(ctx, r.UserID)
	if err != nil {
		return false, err
	}
	unread := make([]models.Item, 0, DailyEmailItems)
	for _, it := range ranked {
		if it.ReadAt == nil {
			unread = append(unread, it)
		}
		if len(unread) == DailyEmailItems {
			break
		}
	}
	if len(unread) == 0 {
		return false, nil
	}

	user, err := s.users.GetByID(ctx, r.UserID)
	if err != nil {
		return false, err
	}
	feeds, err := s.feeds.List(ctx, r.UserID)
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
		s.dailyBody(unread, titles, r.UnsubscribeToken),
		func(ctx context.Context, sendErr error) error {
			if sendErr != nil && !errors.Is(sendErr, mailer.ErrNotConfigured) {
				s.logger.WarnContext(ctx, "daily email: send failed",
					"userID", r.UserID, "error", sendErr)
			}
			return nil
		},
	)
	return true, nil
}

func (s *DailyEmailService) dailyBody(
	items []models.Item,
	titles map[uuid.UUID]string,
	token string,
) string {
	var b strings.Builder
	b.WriteString("Today's top unread items:\n\n")
	for _, it := range items {
		fmt.Fprintf(&b, "- %s (%s)\n  %s\n", it.Title, titles[it.FeedID], it.SourceURL)
	}
	fmt.Fprintf(&b, "\nOpen them all: %s/feeds\n", s.webURL)
	fmt.Fprintf(&b, "Stop this email: %s/api/feeds/email/unsubscribe?token=%s\n",
		s.webURL, token)
	return b.String()
}
