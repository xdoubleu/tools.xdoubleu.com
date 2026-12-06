package connect_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/connect"
	"tools.xdoubleu.com/apps/feeds/internal/models"
	"tools.xdoubleu.com/apps/feeds/internal/services"
	feedsv1 "tools.xdoubleu.com/gen/feeds/v1"
	"tools.xdoubleu.com/internal/kit/constants"
	"tools.xdoubleu.com/internal/kit/logging"
	sharedmodels "tools.xdoubleu.com/internal/models"
)

var errStore = errors.New("store down")

type failingPrefs struct{}

func (failingPrefs) DailyEmailEnabled(context.Context, string) (bool, error) {
	return false, errStore
}
func (failingPrefs) SetDailyEmail(context.Context, string, bool) error {
	return errStore
}
func (failingPrefs) UnsubscribeByToken(context.Context, string) (bool, error) {
	return false, errStore
}

func (failingPrefs) ListDailyDue(
	context.Context, time.Time,
) ([]models.DailyRecipient, error) {
	return nil, errStore
}
func (failingPrefs) MarkDailySent(context.Context, string, time.Time) error {
	return errStore
}

func newHandler() *connect.Handler {
	email := services.NewDailyEmailService(
		logging.NewNopLogger(), failingPrefs{}, nil, nil, nil, nil, "",
	)
	return connect.NewHandler(nil, email, logging.NewNopLogger())
}

func userCtx() context.Context {
	return context.WithValue(
		context.Background(),
		constants.UserContextKey,
		sharedmodels.User{ID: "u1"}, //nolint:exhaustruct // fixture
	)
}

func TestEmailPreferences_RequireUser(t *testing.T) {
	h := newHandler()
	_, err := h.GetEmailPreferences(
		context.Background(), &feedsv1.GetEmailPreferencesRequest{})
	require.Error(t, err)
	_, err = h.SetEmailPreferences(
		context.Background(), &feedsv1.SetEmailPreferencesRequest{})
	require.Error(t, err)
}

func TestEmailPreferences_StoreErrors(t *testing.T) {
	h := newHandler()
	_, err := h.GetEmailPreferences(userCtx(), &feedsv1.GetEmailPreferencesRequest{})
	require.Error(t, err)
	_, err = h.SetEmailPreferences(userCtx(), &feedsv1.SetEmailPreferencesRequest{})
	require.Error(t, err)
}
