// Package feedstest holds what the app's test packages share.
//
//nolint:mnd,exhaustruct,gochecknoglobals //test fixtures
package feedstest

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	feeds "tools.xdoubleu.com/apps/feeds/api"
	feedsv1 "tools.xdoubleu.com/gen/feeds/v1"
	"tools.xdoubleu.com/gen/feeds/v1/feedsv1connect"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/account"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
	"tools.xdoubleu.com/platform/api/mailer"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/notifications"
	"tools.xdoubleu.com/platform/api/testhelper"
)

//nolint:gochecknoglobals //needed for tests
var App *feeds.Feeds

//nolint:gochecknoglobals //needed for tests
var UserID = "4001e9cf-3fbe-4b09-863f-bd1654cfbf76"

//nolint:gochecknoglobals //needed for tests
var DB postgres.DB

// mockWebFetch is testApp's external-content client.
//
//nolint:gochecknoglobals //needed for tests
var MockWebFetch *sharedmocks.MockWebFetchClient

// appUsersRepo lets tests seed users for the problem-email lookup.
//
//nolint:gochecknoglobals //needed for tests
var AppUsersRepo *account.AppUsersRepository

// userEmail is userID's address, seeded by ensureGlobalAppUsers.
const UserEmail = "feeds-test-user@example.com"

// ensureGlobalAppUsers mirrors cmd/api's global migrations so these tests can
// run first, then seeds userID with an email.
func EnsureGlobalAppUsers(db postgres.DB) {
	ctx := context.Background()
	stmts := []string{
		"CREATE SCHEMA IF NOT EXISTS global",
		`CREATE TABLE IF NOT EXISTS global.app_users (
			id           TEXT PRIMARY KEY,
			email        TEXT NOT NULL,
			last_seen    TIMESTAMPTZ NOT NULL DEFAULT now(),
			role         TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('admin','user')),
			display_name TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS global.app_access (
			user_id  TEXT NOT NULL,
			app_name TEXT NOT NULL,
			level    TEXT NOT NULL DEFAULT 'write',
			PRIMARY KEY (user_id, app_name)
		)`,
		// Mirrors cmd/api/migrations/00005_observability.sql for jobqueue.
		`CREATE TABLE IF NOT EXISTS global.job_runs (
			id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
			job_id TEXT NOT NULL,
			started_at TIMESTAMPTZ NOT NULL,
			duration_ms BIGINT NOT NULL,
			success BOOLEAN NOT NULL,
			error TEXT
		)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			panic(err)
		}
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO global.app_users (id, email)
		VALUES ($1, $2)
		ON CONFLICT (id) DO UPDATE SET email = EXCLUDED.email
	`, UserID, UserEmail); err != nil {
		panic(err)
	}
}

func GetRoutes() http.Handler {
	return gatetest.BuildMux(App)
}

// emailWebhookSecret is built at runtime so secret scanners don't flag a
// whsec_-shaped literal; a function to satisfy gochecknoglobals.
func EmailWebhookSecret() string {
	return FakeWebhookSecret("FAKE-SECRET-FOR-TESTS-DO-NOT-USE")
}

// fakeWebhookSecret builds a valid "whsec_"+base64 secret from a seed.
func FakeWebhookSecret(seed string) string {
	return "whsec_" + base64.StdEncoding.EncodeToString([]byte(seed))
}

// signEmailWebhookBody signs body with Resend's Svix scheme.
func SignEmailWebhookBody(t *testing.T, secret, id string, body []byte) http.Header {
	t.Helper()
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	require.NoError(t, err)

	mac := hmac.New(sha256.New, raw)
	mac.Write([]byte(id + "." + timestamp + "." + string(body)))
	sig := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	h := http.Header{}
	h.Set("Content-Type", "application/json")
	h.Set("svix-id", id)
	h.Set("svix-timestamp", timestamp)
	h.Set("svix-signature", "v1,"+sig)
	return h
}

type ResendReceivingStub struct {
	server *httptest.Server
	HTML   string
	Status int
}

func NewResendReceivingStub(t *testing.T) *ResendReceivingStub {
	t.Helper()
	//nolint:exhaustruct // server assigned right below, once the stub exists
	stub := &ResendReceivingStub{HTML: "<p>Hello subscriber</p>", Status: http.StatusOK}
	stub.server = httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "Bearer test-resend-key", r.Header.Get("Authorization"))
			w.WriteHeader(stub.Status)
			_ = json.NewEncoder(w).Encode(map[string]string{"html": stub.HTML})
		},
	))
	t.Cleanup(stub.server.Close)
	feeds.SetResendAPIBaseURL(stub.server.URL)
	t.Cleanup(func() { feeds.SetResendAPIBaseURL("https://api.resend.com") })
	return stub
}

func CreateEmailFeedFor(
	t *testing.T, mux http.Handler,
) (string, string, feedsv1connect.FeedServiceClient) {
	t.Helper()
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	client := feedsv1connect.NewFeedServiceClient(
		connect.NewClient(
			connecthttp.NewTransport(
				http.DefaultClient,
				ts.URL,
				connecthttp.WithReadMaxBytes(0),
			),
		),
	)

	resp, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Kind: feedsv1.FeedKind_FEED_KIND_EMAIL,
		},
	)
	require.NoError(t, err)

	addr := resp.Feed.InboundAddress
	local, _, ok := strings.Cut(addr, "@")
	require.True(t, ok, "inbound address must contain @: %s", addr)
	return resp.Feed.Id, local, client
}

func PostWebhook(
	mux http.Handler,
	body []byte,
	headers http.Header,
) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/feeds/email/inbound",
		bytes.NewReader(body),
	)
	for k, vs := range headers {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// messageIDFor mirrors inboundPayload's message_id, the ingest dedup key.
func MessageIDFor(emailID string) string {
	return "<" + emailID + "@example.com>"
}

func InboundPayload(to, subject, emailID string) []byte {
	payload, _ := json.Marshal(map[string]any{
		"type": "email.received",
		"data": map[string]any{
			"email_id":   emailID,
			"message_id": MessageIDFor(emailID),
			"from":       "newsletter@example.com",
			"to":         []string{to},
			"subject":    subject,
		},
	})
	return payload
}

// itemBySourceURL polls ListFeedItems for an item with the given source URL.
func ItemBySourceURL(
	t *testing.T, client feedsv1connect.FeedServiceClient, sourceURL string,
) *feedsv1.Item {
	t.Helper()
	resp, err := client.ListFeedItems(
		context.Background(), &feedsv1.ListFeedItemsRequest{},
	)
	require.NoError(t, err)
	for _, item := range resp.Items {
		if item.SourceUrl == sourceURL {
			return item
		}
	}
	return nil
}

// seedAgedItem inserts an item that arrived age ago; extra is appended to the
// column assignments, e.g. "read_at = now()".
func SeedAgedItem(
	t *testing.T,
	feedID, title string,
	age time.Duration,
	extra string,
) string {
	t.Helper()
	var itemID string
	require.NoError(t, DB.QueryRow(context.Background(), `
		INSERT INTO feeds.items
		    (feed_id, guid, title, source_url, published_at, created_at)
		VALUES ($1, $5, $2, $3, now(), now() - make_interval(secs => $4))
		RETURNING id
	`, feedID, title, "https://example.com/"+title,
		age.Seconds(), uuid.NewString()).Scan(&itemID))
	if extra != "" {
		_, err := DB.Exec(context.Background(),
			`UPDATE feeds.items SET `+extra+` WHERE id = $1`, itemID)
		require.NoError(t, err)
	}
	return itemID
}

// dismissItemInDB records a dismissed signal for itemID.
func DismissItemInDB(t *testing.T, itemID string) {
	t.Helper()
	_, err := DB.Exec(context.Background(), `
		INSERT INTO feeds.item_signals (user_id, item_id, feed_id, kind)
		SELECT f.user_id, i.id, i.feed_id, 'dismissed'
		FROM feeds.items i JOIN feeds.feeds f ON f.id = i.feed_id
		WHERE i.id = $1`, itemID)
	require.NoError(t, err)
}

func NewFeedsClient(t *testing.T) feedsv1connect.FeedServiceClient {
	t.Helper()
	ts := httptest.NewServer(GetRoutes())
	t.Cleanup(ts.Close)
	return feedsv1connect.NewFeedServiceClient(
		connect.NewClient(
			connecthttp.NewTransport(
				http.DefaultClient,
				ts.URL,
				connecthttp.WithReadMaxBytes(0),
			),
		),
	)
}

func UniqueBlogBase() string {
	return "https://blog-" + uuid.NewString() + ".example.com"
}

const ItemContent = "<p>Lorem ipsum article body.</p>"

// articlePageHTML builds a minimal readability-extractable HTML page.
func ArticlePageHTML(title string) string {
	return `<!DOCTYPE html><html><head><title>` + title + `</title></head><body>` +
		`<article><h1>` + title + `</h1><p>Lorem ipsum dolor sit amet, ` +
		`consectetur adipiscing elit. Sed do eiusmod tempor incididunt ut ` +
		`labore et dolore magna aliqua. Ut enim ad minim veniam, quis ` +
		`nostrud exercitation ullamco laboris nisi ut aliquip ex ea commodo ` +
		`consequat.</p></article></body></html>`
}

// RssItem is one <item> in a hand-built RSS feed.
type RssItem struct {
	Title, Link, GUID, Content string
}

func RssXML(feedTitle string, items ...RssItem) string {
	body := `<?xml version="1.0"?><rss version="2.0" ` +
		`xmlns:content="http://purl.org/rss/1.0/modules/content/">` +
		`<channel><title>` + feedTitle + `</title>`
	for _, it := range items {
		body += `<item><title>` + it.Title + `</title><link>` + it.Link +
			`</link><guid>` + it.GUID + `</guid>`
		if it.Content != "" {
			body += `<content:encoded><![CDATA[` + it.Content + `]]></content:encoded>`
		}
		body += `</item>`
	}
	body += `</channel></rss>`
	return body
}

// countSeenRows counts feeds.items rows for feedID, including dedup markers.
func CountSeenRows(t *testing.T, feedID string) int {
	t.Helper()
	var count int
	err := DB.QueryRow(
		context.Background(),
		"SELECT count(*) FROM feeds.items WHERE feed_id = $1",
		feedID,
	).Scan(&count)
	require.NoError(t, err)
	return count
}

// fetchItemContent fetches an item's body via GetFeedItem (lists omit it).
func FetchItemContent(
	t *testing.T,
	client feedsv1connect.FeedServiceClient,
	itemID string,
) string {
	t.Helper()
	resp, err := client.GetFeedItem(
		context.Background(),
		&feedsv1.GetFeedItemRequest{ItemId: itemID},
	)
	require.NoError(t, err)
	return resp.Item.ContentHtml
}

// waitForFeedImport waits until the feed's background import lands an item.
func WaitForFeedImport(
	t *testing.T,
	client feedsv1connect.FeedServiceClient,
	feedID string,
) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.ListFeedItems(
			context.Background(), &feedsv1.ListFeedItemsRequest{},
		)
		require.NoError(t, err)
		for _, item := range resp.Items {
			if item.FeedId == feedID {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("feed %s never imported any items", feedID)
}

// Setup migrates a fresh feeds schema and sets App, DB, MockWebFetch and
// AppUsersRepo.
func Setup() {
	cfg := testhelper.NewTestConfig()
	cfg.EmailInboundDomain = "mail.example.com"
	cfg.EmailInboundSecret = EmailWebhookSecret()
	cfg.ResendAPIKey = "test-resend-key"

	postgresDB := testhelper.ConnectTestDB(cfg.DBDsn)
	DB = postgresDB
	auth := sharedmocks.NewMockedAuthService(UserID)

	EnsureGlobalAppUsers(postgresDB)
	AppUsersRepo = account.NewAppUsersRepository(postgresDB)

	MockWebFetch = sharedmocks.NewMockWebFetchClient()
	// Not-configured mailer; notify tests build their own FeedService.
	App = feeds.NewInner(
		context.Background(),
		auth,
		logging.NewNopLogger(),
		cfg,
		postgresDB,
		MockWebFetch,
		notifications.New(
			context.Background(),
			logging.NewNopLogger(),
			mailer.New("", "", ""),
		),
		AppUsersRepo,
	)

	if _, err := postgresDB.Exec(
		context.Background(), "DROP SCHEMA IF EXISTS feeds CASCADE",
	); err != nil {
		panic(err)
	}

	if err := App.ApplyMigrations(context.Background(), postgresDB); err != nil {
		panic(err)
	}
}
