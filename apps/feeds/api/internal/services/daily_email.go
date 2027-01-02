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
	"tools.xdoubleu.com/common/api/clients/connections"
	"tools.xdoubleu.com/common/api/push"
)

const (
	// dailyEmailHour is the first UTC hour the email goes out.
	dailyEmailHour = 7
	dayLength      = 24 * time.Hour
)

// DailyEmailService emails each opted-in user their strong unread items (the
// Today card's top 5) once a morning.
type DailyEmailService struct {
	logger *slog.Logger
	prefs  emailPreferencesStore
	top    topItemsLister
	feeds  feedsStore
	mail   Mail
	webURL string
	push   PushNotifier
}

func NewDailyEmailService(
	logger *slog.Logger,
	prefs emailPreferencesStore,
	top topItemsLister,
	feeds feedsStore,
	mail Mail,
	webURL string,
) *DailyEmailService {
	return &DailyEmailService{
		logger: logger,
		prefs:  prefs,
		top:    top,
		feeds:  feeds,
		mail:   mail,
		webURL: webURL,
		push:   nil,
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

// ProblemEmailEnabled reports whether userID receives problem emails.
func (s *DailyEmailService) ProblemEmailEnabled(
	ctx context.Context,
	userID string,
) (bool, error) {
	return s.prefs.ProblemEmailEnabled(ctx, userID)
}

// SetProblemEmail opts userID in or out of problem emails.
func (s *DailyEmailService) SetProblemEmail(
	ctx context.Context,
	userID string,
	enabled bool,
) error {
	return s.prefs.SetProblemEmail(ctx, userID, enabled)
}

// SendDue sends today's email to every opted-in user not yet handled today, from
// dailyEmailHour UTC on; it returns the number sent. A user whose list has no
// unread item, or who can't get mail, is skipped for the day. A failed user is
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
		mailed, sendErr := s.sendOne(ctx, userID)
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
		if mailed {
			sent++
		}
	}
	return sent, nil
}

// sendOne sends one user's email; false means there was nothing to send, or nobody
// to send it to.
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

	feeds, err := s.feeds.List(ctx, userID)
	if err != nil {
		return false, err
	}
	titles := make(map[uuid.UUID]string, len(feeds))
	for _, f := range feeds {
		titles[f.ID] = titleOrDefault(f.Title, f.URL)
	}

	title := fmt.Sprintf("Your top %d feed items today", len(unread))
	if s.push != nil {
		_, pushErr := s.push.Notify(ctx, userID, push.Notification{
			Title: title,
			Body:  "Your daily picks are ready.",
			URL:   s.webURL,
			Tag:   "feeds-daily",
		})
		if pushErr != nil {
			s.logger.WarnContext(ctx, "daily email: push failed",
				"userID", userID, "error", pushErr)
		}
	}
	err = s.mail.Mail(ctx, userID,
		title,
		s.dailyBody(unread, titles),
	)
	if errors.Is(err, connections.ErrNoMail) {
		return false, nil
	}
	return err == nil, err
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
	fmt.Fprintf(&b, "\nOpen them all: %s\n", s.webURL)
	b.WriteString("You can turn this email off in the settings there.\n")
	return b.String()
}
