package jobs

import (
	"context"
	"log/slog"
	"time"

	"tools.xdoubleu.com/apps/feeds/api/internal/services"
)

// DailyEmailJob queues each opted-in user's morning email; it runs hourly
// and the service sends once per user per day, from 07:00 UTC.
type DailyEmailJob struct {
	email *services.DailyEmailService
	now   func() time.Time
}

func NewDailyEmailJob(email *services.DailyEmailService) *DailyEmailJob {
	return &DailyEmailJob{email: email, now: time.Now}
}

func (j *DailyEmailJob) ID() string {
	return "feeds-daily-email"
}

func (j *DailyEmailJob) RunEvery() time.Duration {
	return time.Hour
}

func (j *DailyEmailJob) Run(ctx context.Context, logger *slog.Logger) error {
	sent, err := j.email.SendDue(ctx, j.now())
	if err != nil {
		return err
	}
	if sent > 0 {
		logger.InfoContext(ctx, "queued daily feed emails", "count", sent)
	}
	return nil
}
