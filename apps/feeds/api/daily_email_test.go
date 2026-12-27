package feeds_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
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
	"tools.xdoubleu.com/platform/api/gate/gatetest"
	"tools.xdoubleu.com/platform/api/mailer"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/notifications"
	"tools.xdoubleu.com/platform/api/testhelper"
)

// dailyEmailEnv is a feeds app mailing through a capturing server.
type dailyEmailEnv struct {
	app     *feeds.Feeds
	mailSrv *capturingMailServer
	notif   *notifications.Service
	server  *httptest.Server
}

func newDailyEmailEnv(t *testing.T) *dailyEmailEnv {
	t.Helper()
	mailSrv := newCapturingMailServer(t)
	mailer.SetBaseURL(mailSrv.URL)
	t.Cleanup(func() { mailer.SetBaseURL("https://api.resend.com") })

	cfg := testhelper.NewTestConfig()
	cfg.ResendAPIKey = "test-resend-key"
	notif := notifications.New(
		t.Context(),
		logging.NewNopLogger(),
		mailer.New("test-resend-key", "feeds@example.com", ""),
	)
	app := feeds.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(feedstest.UserID),
		logging.NewNopLogger(),
		cfg,
		feedstest.DB,
		sharedmocks.NewMockWebFetchClient(),
		notif,
		feedstest.AppUsersRepo,
	)
	ts := httptest.NewServer(gatetest.BuildMux(app))
	t.Cleanup(ts.Close)
	return &dailyEmailEnv{app: app, mailSrv: mailSrv, notif: notif, server: ts}
}

// mailsTo returns the captured sends addressed to email.
func (e *dailyEmailEnv) mailsTo(email string) []map[string]any {
	e.mailSrv.mu.Lock()
	defer e.mailSrv.mu.Unlock()
	var out []map[string]any
	for _, m := range e.mailSrv.sends {
		if to, ok := m["to"].([]any); ok && len(to) == 1 && to[0] == email {
			out = append(out, m)
		}
	}
	return out
}

// seedDailyUser adds a user with a read history and one feed of n fresh items,
// the first read.
func seedDailyUser(t *testing.T, n int) (string, string) {
	t.Helper()
	ctx := context.Background()
	uid := uuid.NewString()
	email := uid + "@example.com"
	_, err := feedstest.DB.Exec(ctx,
		`INSERT INTO global.app_users (id, email) VALUES ($1, $2)`, uid, email)
	require.NoError(t, err)
	var feedID string
	require.NoError(t, feedstest.DB.QueryRow(ctx, `
		INSERT INTO feeds.feeds (user_id, url, title, source_type)
		VALUES ($1, $2, 'Daily feed', 'rss') RETURNING id
	`, uid, feedstest.UniqueBlogBase()+"/feed.xml").Scan(&feedID))
	// A loved feed (opened history) makes fresh items strong.
	_, err = feedstest.DB.Exec(ctx, `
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
	return uid, email
}

func morning() time.Time {
	return time.Now().UTC().Truncate(24 * time.Hour).Add(8 * time.Hour)
}

func unsubscribeToken(t *testing.T, uid string) string {
	t.Helper()
	var token string
	require.NoError(t, feedstest.DB.QueryRow(context.Background(),
		`SELECT unsubscribe_token FROM feeds.email_preferences WHERE user_id = $1`,
		uid).Scan(&token))
	return token
}

func TestDailyEmail_SendsTopUnreadOncePerDay(t *testing.T) {
	env := newDailyEmailEnv(t)
	uid, email := seedDailyUser(t, 8)
	ctx := context.Background()

	sent, err := env.app.Services.Email.SendDue(ctx, morning().Add(-2*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, 0, sent, "before the send hour")

	_, err = env.app.Services.Email.SendDue(ctx, morning())
	require.NoError(t, err)
	env.notif.WaitUntilDone()

	mails := env.mailsTo(email)
	require.Len(t, mails, 1)
	assert.Equal(t, "Your top 5 feed items today", mails[0]["subject"])
	body, _ := mails[0]["text"].(string)
	assert.Equal(t, 5, strings.Count(body, "- Item"))
	assert.NotContains(t, body, "Item0", "read items aren't listed")
	assert.Contains(t, body,
		"/api/feeds/email/unsubscribe?token="+unsubscribeToken(t, uid))

	_, err = env.app.Services.Email.SendDue(ctx, morning().Add(time.Hour))
	require.NoError(t, err)
	env.notif.WaitUntilDone()
	assert.Len(t, env.mailsTo(email), 1, "once per day")

	_, err = env.app.Services.Email.SendDue(ctx, morning().Add(24*time.Hour))
	require.NoError(t, err)
	env.notif.WaitUntilDone()
	assert.Len(t, env.mailsTo(email), 2, "again the next day")
}

func TestDailyEmail_SkipsUserWithoutUnreadItems(t *testing.T) {
	env := newDailyEmailEnv(t)
	_, email := seedDailyUser(t, 1) // its only item is read

	_, err := env.app.Services.Email.SendDue(context.Background(), morning())
	require.NoError(t, err)
	env.notif.WaitUntilDone()

	assert.Empty(t, env.mailsTo(email))
}

func TestDailyEmail_UnsubscribeLink(t *testing.T) {
	env := newDailyEmailEnv(t)
	uid, email := seedDailyUser(t, 3)
	ctx := context.Background()

	_, err := env.app.Services.Email.SendDue(ctx, morning())
	require.NoError(t, err)
	env.notif.WaitUntilDone()
	token := unsubscribeToken(t, uid)
	link := env.server.URL + "/feeds/email/unsubscribe"

	// GET only confirms, so link prefetchers don't unsubscribe anyone.
	resp, err := http.Get(link + "?token=" + token)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	enabled, err := env.app.Services.Email.DailyEmailEnabled(ctx, uid)
	require.NoError(t, err)
	assert.True(t, enabled)

	resp, err = http.Get(link)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	resp, err = http.PostForm(link, url.Values{"token": {"nope"}})
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	resp, err = http.PostForm(link, url.Values{"token": {token}})
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	enabled, err = env.app.Services.Email.DailyEmailEnabled(ctx, uid)
	require.NoError(t, err)
	assert.False(t, enabled)

	_, err = env.app.Services.Email.SendDue(ctx, morning().Add(24*time.Hour))
	require.NoError(t, err)
	env.notif.WaitUntilDone()
	assert.Len(t, env.mailsTo(email), 1, "no email after unsubscribing")
}

func TestEmailPreferences_RPC(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	ctx := context.Background()

	got, err := client.GetEmailPreferences(ctx, &feedsv1.GetEmailPreferencesRequest{})
	require.NoError(t, err)
	assert.True(t, got.DailyEmail, "opted in by default")

	_, err = client.SetEmailPreferences(ctx,
		&feedsv1.SetEmailPreferencesRequest{DailyEmail: false})
	require.NoError(t, err)
	got, err = client.GetEmailPreferences(ctx, &feedsv1.GetEmailPreferencesRequest{})
	require.NoError(t, err)
	assert.False(t, got.DailyEmail)

	_, err = client.SetEmailPreferences(ctx,
		&feedsv1.SetEmailPreferencesRequest{DailyEmail: true})
	require.NoError(t, err)
	got, err = client.GetEmailPreferences(ctx, &feedsv1.GetEmailPreferencesRequest{})
	require.NoError(t, err)
	assert.True(t, got.DailyEmail)
}

func TestDailyEmailJob_Runs(t *testing.T) {
	env := newDailyEmailEnv(t)
	require.NoError(t, env.app.RunDailyEmailNow(context.Background()))
}
