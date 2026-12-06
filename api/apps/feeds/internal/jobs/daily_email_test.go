package jobs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/internal/models"
	"tools.xdoubleu.com/apps/feeds/internal/services"
	"tools.xdoubleu.com/internal/kit/logging"
	sharedmodels "tools.xdoubleu.com/internal/models"
	"tools.xdoubleu.com/internal/platform/mailer"
	"tools.xdoubleu.com/internal/platform/notifications"
)

type fakePrefs struct {
	due []models.DailyRecipient
	err error
}

func (fakePrefs) DailyEmailEnabled(context.Context, string) (bool, error)  { return true, nil }
func (fakePrefs) SetDailyEmail(context.Context, string, bool) error        { return nil }
func (fakePrefs) UnsubscribeByToken(context.Context, string) (bool, error) { return true, nil }
func (f fakePrefs) ListDailyDue(
	context.Context, time.Time,
) ([]models.DailyRecipient, error) {
	return f.due, f.err
}
func (fakePrefs) MarkDailySent(context.Context, string, time.Time) error { return nil }

type fakeTop struct{}

func (fakeTop) ListTopItems(context.Context, string) ([]models.Item, error) {
	return []models.Item{{ID: uuid.New(), Title: "T", SourceURL: "https://x.test"}}, nil
}

type fakeUsers struct{}

func (fakeUsers) GetByID(context.Context, string) (*sharedmodels.User, error) {
	return &sharedmodels.User{Email: "u@example.com"}, nil
}

func newJob(prefs fakePrefs) *DailyEmailJob {
	logger := logging.NewNopLogger()
	notif := notifications.New(
		context.Background(), logger, mailer.New("", "", ""),
	)
	return NewDailyEmailJob(services.NewDailyEmailService(
		logger, prefs, fakeTop{}, nil, notif, fakeUsers{}, "https://web.test",
	))
}

func TestDailyEmailJob_Metadata(t *testing.T) {
	j := newJob(fakePrefs{})
	assert.Equal(t, "feeds-daily-email", j.ID())
	assert.Equal(t, time.Hour, j.RunEvery())
}

func TestDailyEmailJob_ReturnsStoreError(t *testing.T) {
	j := newJob(fakePrefs{err: errors.New("db down")})
	j.now = func() time.Time { return time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC) }

	require.Error(t, j.Run(context.Background(), logging.NewNopLogger()))
}
