package feeds_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	feeds "tools.xdoubleu.com/apps/feeds/api"
	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	feedsv1 "tools.xdoubleu.com/gen/feeds/v1"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/connections"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/push"
	"tools.xdoubleu.com/platform/api/testhelper"
)

// dailyEmailEnv is a feeds app whose mails a test can read.
type dailyEmailEnv struct {
	app  *feeds.Feeds
	mail *feedstest.Mail
}

func newDailyEmailEnv(t *testing.T) *dailyEmailEnv {
	t.Helper()
	mail := &feedstest.Mail{}
	cfg := testhelper.NewTestConfig()
	cfg.WebURL = "https://feeds.test"
	app := feeds.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(feedstest.UserID),
		logging.NewNopLogger(),
		cfg,
		feedstest.DB,
		sharedmocks.NewMockWebFetchClient(),
		mail,
	)
	return &dailyEmailEnv{app: app, mail: mail}
}

func TestNewInnerUsesTheProcessPushService(t *testing.T) {
	cfg := testhelper.NewTestConfig()
	svc := push.NewService(nil, nil, "", logging.NewNopLogger())
	app := feeds.NewInner(
		push.WithService(context.Background(), svc),
		sharedmocks.NewMockedAuthService(feedstest.UserID),
		logging.NewNopLogger(),
		cfg,
		feedstest.DB,
		sharedmocks.NewMockWebFetchClient(),
		&feedstest.Mail{},
	)
	require.NotNil(t, app.Services.Email)
}

// seedDailyUser adds a user with a read history and one feed of n fresh items,
// the first read.
func seedDailyUser(t *testing.T, n int) string {
	t.Helper()
	ctx := context.Background()
	uid := uuid.NewString()
	var feedID string
	require.NoError(t, feedstest.DB.QueryRow(ctx, `
		INSERT INTO feeds.feeds (user_id, url, title, source_type)
		VALUES ($1, $2, 'Daily feed', 'rss') RETURNING id
	`, uid, feedstest.UniqueBlogBase()+"/feed.xml").Scan(&feedID))
	// A loved feed (opened history) makes fresh items strong.
	_, err := feedstest.DB.Exec(ctx, `
		INSERT INTO feeds.items (feed_id, guid, title, source_url, published_at,
		                         read_at)
		SELECT $1, 'hist-' || g, 'hist', 'https://example.com/h',
		       now() - interval '5 days', now() - interval '4 days'
		FROM generate_series(1, 20) g
	`, feedID)
	require.NoError(t, err)
	_, err = feedstest.DB.Exec(ctx, `
		INSERT INTO feeds.item_signals (user_id, item_id, feed_id, topic, kind)
		SELECT $2, i.id, i.feed_id, '', 'opened'
		FROM feeds.items i WHERE i.feed_id = $1
	`, feedID, uid)
	require.NoError(t, err)
	for i := range n {
		title := fmt.Sprintf("Item%d", i)
		feedstest.SeedAgedItem(t, feedID, title, time.Duration(i)*time.Minute, "")
	}
	_, err = feedstest.DB.Exec(ctx,
		`UPDATE feeds.items SET read_at = now() WHERE feed_id = $1 AND title = 'Item0'`,
		feedID)
	require.NoError(t, err)
	return uid
}

func morning() time.Time {
	return time.Now().UTC().Truncate(24 * time.Hour).Add(8 * time.Hour)
}

func TestDailyEmail_SendsTopUnreadOncePerDay(t *testing.T) {
	env := newDailyEmailEnv(t)
	uid := seedDailyUser(t, 8)
	ctx := context.Background()

	sent, err := env.app.Services.Email.SendDue(ctx, morning().Add(-2*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, 0, sent, "before the send hour")

	_, err = env.app.Services.Email.SendDue(ctx, morning())
	require.NoError(t, err)

	mails := env.mail.To(uid)
	require.Len(t, mails, 1)
	assert.Equal(t, "Your top 5 feed items today", mails[0].Subject)
	body := mails[0].Text
	assert.Contains(t, body, "Open them all: https://feeds.test\n")
	assert.Equal(t, 5, strings.Count(body, "- Item"))
	assert.NotContains(t, body, "Item0", "read items aren't listed")
	assert.Contains(t, body, "turn this email off in the settings")
	assert.NotContains(t, body, "token=")

	_, err = env.app.Services.Email.SendDue(ctx, morning().Add(time.Hour))
	require.NoError(t, err)
	assert.Len(t, env.mail.To(uid), 1, "once per day")

	_, err = env.app.Services.Email.SendDue(ctx, morning().Add(24*time.Hour))
	require.NoError(t, err)
	assert.Len(t, env.mail.To(uid), 2, "again the next day")
}

func TestDailyEmail_SkipsUserWithoutUnreadItems(t *testing.T) {
	env := newDailyEmailEnv(t)
	uid := seedDailyUser(t, 1) // its only item is read

	_, err := env.app.Services.Email.SendDue(context.Background(), morning())
	require.NoError(t, err)

	assert.Empty(t, env.mail.To(uid))
}

func TestDailyEmail_OneFailingUserDoesNotStopTheOthers(t *testing.T) {
	env := newDailyEmailEnv(t)
	ctx := context.Background()
	broken, gone := seedDailyUser(t, 3), seedDailyUser(t, 3)
	uid := seedDailyUser(t, 3)
	env.mail.Fail(broken, feedstest.ErrMail)
	env.mail.Fail(gone, connections.ErrNoMail)

	_, err := env.app.Services.Email.SendDue(ctx, morning())
	require.NoError(t, err)

	assert.Len(t, env.mail.To(uid), 1)

	env.mail.Fail(broken, nil)
	env.mail.Fail(gone, nil)
	_, err = env.app.Services.Email.SendDue(ctx, morning().Add(time.Hour))
	require.NoError(t, err)
	assert.Len(t, env.mail.To(broken), 1, "what failed is tried again")
	assert.Empty(t, env.mail.To(gone), "who can't get mail isn't, that day")
	assert.Len(t, env.mail.To(uid), 1)
}

func TestDailyEmail_StopsWhenTurnedOff(t *testing.T) {
	env := newDailyEmailEnv(t)
	uid := seedDailyUser(t, 3)
	ctx := context.Background()

	require.NoError(t, env.app.Services.Email.SetDailyEmail(ctx, uid, false))
	_, err := env.app.Services.Email.SendDue(ctx, morning())
	require.NoError(t, err)

	assert.Empty(t, env.mail.To(uid))
}

func TestEmailPreferences_RPC(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	ctx := context.Background()

	got, err := client.GetEmailPreferences(ctx, &feedsv1.GetEmailPreferencesRequest{})
	require.NoError(t, err)
	assert.True(t, got.DailyEmail, "opted in by default")
	assert.True(t, got.ProblemEmail, "opted in by default")

	_, err = client.SetEmailPreferences(ctx,
		&feedsv1.SetEmailPreferencesRequest{DailyEmail: false, ProblemEmail: false})
	require.NoError(t, err)
	got, err = client.GetEmailPreferences(ctx, &feedsv1.GetEmailPreferencesRequest{})
	require.NoError(t, err)
	assert.False(t, got.DailyEmail)
	assert.False(t, got.ProblemEmail)

	_, err = client.SetEmailPreferences(ctx,
		&feedsv1.SetEmailPreferencesRequest{DailyEmail: true, ProblemEmail: true})
	require.NoError(t, err)
	got, err = client.GetEmailPreferences(ctx, &feedsv1.GetEmailPreferencesRequest{})
	require.NoError(t, err)
	assert.True(t, got.DailyEmail)
	assert.True(t, got.ProblemEmail)
}

func TestDailyEmailJob_Runs(t *testing.T) {
	env := newDailyEmailEnv(t)
	require.NoError(t, env.app.RunDailyEmailNow(context.Background()))
}
