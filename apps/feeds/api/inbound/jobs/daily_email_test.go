package jobs_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/inbound/jobs"
	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/apps/feeds/api/internal/services"
	shareddomain "tools.xdoubleu.com/internal/domain"
	"tools.xdoubleu.com/internal/kit/logging"
	"tools.xdoubleu.com/internal/platform/mailer"
	"tools.xdoubleu.com/internal/platform/notifications"
)

type fakePrefs struct {
	due []domain.DailyRecipient
	err error
}

func (fakePrefs) DailyEmailEnabled(context.Context, string) (bool, error) {
	return true, nil
}
func (fakePrefs) SetDailyEmail(context.Context, string, bool) error {
	return nil
}
func (fakePrefs) UnsubscribeByToken(context.Context, string) (bool, error) {
	return true, nil
}
func (f fakePrefs) ListDailyDue(
	context.Context, time.Time,
) ([]domain.DailyRecipient, error) {
	return f.due, f.err
}
func (fakePrefs) MarkDailySent(context.Context, string, time.Time) error {
	return nil
}

type fakeTop struct{}

func (fakeTop) ListStrongItems(context.Context, string) ([]domain.Item, error) {
	item := domain.Item{ID: uuid.New(), Title: "T"} //nolint:exhaustruct // fixture
	return []domain.Item{item}, nil
}

type fakeUsers struct{}

func (fakeUsers) GetByID(context.Context, string) (*shareddomain.User, error) {
	//nolint:exhaustruct // fixture
	u := shareddomain.User{ID: "u", Email: "u@example.com"}
	return &u, nil
}

func newJob(prefs fakePrefs) *jobs.DailyEmailJob {
	logger := logging.NewNopLogger()
	notif := notifications.New(
		context.Background(), logger, mailer.New("", "", ""),
	)
	return jobs.NewDailyEmailJob(services.NewDailyEmailService(
		logger, prefs, fakeTop{}, nil, notif, fakeUsers{}, "https://web.test",
	))
}

func TestDailyEmailJob_Metadata(t *testing.T) {
	j := newJob(fakePrefs{due: nil, err: nil})
	assert.Equal(t, "feeds-daily-email", j.ID())
	assert.Equal(t, time.Hour, j.RunEvery())
}

func TestDailyEmailJob_ReturnsStoreError(t *testing.T) {
	j := newJob(fakePrefs{due: nil, err: errors.New("db down")})
	j.SetNow(func() time.Time { return time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC) })

	require.Error(t, j.Run(context.Background(), logging.NewNopLogger()))
}
