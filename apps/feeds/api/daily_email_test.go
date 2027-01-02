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
	"tools.xdoubleu.com/common/api/clients/connections"
	"tools.xdoubleu.com/common/api/kit/logging"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
	"tools.xdoubleu.com/common/api/push"
	"tools.xdoubleu.com/common/api/testhelper"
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

func TestEmailPreferences(t *testing.T) {
	email := feedstest.App.Services.Email
	ctx := context.Background()
	check := func(wantDaily, wantProblem bool) {
		t.Helper()
		daily, err := email.DailyEmailEnabled(ctx, feedstest.UserID)
		require.NoError(t, err)
		problem, err := email.ProblemEmailEnabled(ctx, feedstest.UserID)
		require.NoError(t, err)
		assert.Equal(t, wantDaily, daily)
		assert.Equal(t, wantProblem, problem)
	}

	check(true, true)

	require.NoError(t, email.SetDailyEmail(ctx, feedstest.UserID, false))
	require.NoError(t, email.SetProblemEmail(ctx, feedstest.UserID, false))
	check(false, false)

	require.NoError(t, email.SetDailyEmail(ctx, feedstest.UserID, true))
	require.NoError(t, email.SetProblemEmail(ctx, feedstest.UserID, true))
	check(true, true)
}

func TestDailyEmailJob_Runs(t *testing.T) {
	env := newDailyEmailEnv(t)
	require.NoError(t, env.app.RunDailyEmailNow(context.Background()))
}
