package http_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	feeds "tools.xdoubleu.com/apps/feeds/api"
	feedshttp "tools.xdoubleu.com/apps/feeds/api/inbound/http"
	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
	"tools.xdoubleu.com/platform/api/mailer"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/notifications"
)

const (
	ok          = http.StatusOK
	created     = http.StatusCreated
	gone        = http.StatusNoContent
	forbidden   = http.StatusForbidden
	unknown     = http.StatusNotFound
	conflict    = http.StatusConflict
	refused     = http.StatusUnprocessableEntity
	accepted    = http.StatusAccepted
	unavailable = http.StatusServiceUnavailable

	get  = http.MethodGet
	post = http.MethodPost
	put  = http.MethodPut
	del  = http.MethodDelete
)

type body map[string]any

func TestMain(m *testing.M) {
	feedstest.Setup()
	os.Exit(m.Run())
}

// client sends requests as one user.
type client struct {
	t   *testing.T
	url string
}

func serve(t *testing.T, app *feeds.Feeds) client {
	t.Helper()
	ts := httptest.NewServer(gatetest.BuildMux(feeds.Standalone{Feeds: app}))
	t.Cleanup(ts.Close)
	return client{t: t, url: ts.URL + "/feeds"}
}

// newClient sends requests as the user of the tests, who follows nothing yet.
func newClient(t *testing.T) client {
	t.Helper()
	for _, table := range []string{"feeds", "filter_rules", "item_signals"} {
		_, err := feedstest.DB.Exec(t.Context(),
			"DELETE FROM feeds."+table+" WHERE user_id = $1", feedstest.UserID)
		require.NoError(t, err)
	}
	return serve(t, feedstest.App)
}

// as sends requests on the same data as somebody else.
func as(t *testing.T, who auth.Service, cfg config.Config) client {
	t.Helper()
	return serve(t, feeds.NewInner(
		t.Context(), who, feedstest.App.Logger, cfg, feedstest.DB,
		feedstest.MockWebFetch,
		notifications.New(t.Context(), feedstest.App.Logger, mailer.New("", "", "")),
		feedstest.AppUsersRepo,
	))
}

func stranger(t *testing.T) client {
	t.Helper()
	return as(t,
		sharedmocks.NewMockedAuthService(uuid.NewString()), feedstest.App.Config)
}

// send returns the status and the raw answer.
func (c client) send(method, path string, in any) (int, string) {
	c.t.Helper()
	var sent io.Reader = http.NoBody
	if in != nil {
		raw, err := json.Marshal(in)
		require.NoError(c.t, err)
		sent = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(c.t.Context(), method, c.url+path, sent)
	require.NoError(c.t, err)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	require.NoError(c.t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	require.NoError(c.t, err)
	return res.StatusCode, string(raw)
}

func (c client) status(method, path string, in any) int {
	c.t.Helper()
	status, _ := c.send(method, path, in)
	return status
}

// want sends a request that has to succeed, and reads its answer.
func want[T any](c client, status int, method, path string, in any) T {
	c.t.Helper()
	got, raw := c.send(method, path, in)
	require.Equal(c.t, status, got, raw)
	var out T
	require.NoError(c.t, json.Unmarshal([]byte(raw), &out))
	return out
}

func read[T any](c client, path string) T {
	c.t.Helper()
	return want[T](c, ok, get, path, nil)
}

// feed follows a new feed that has nothing in it yet, and returns its ID.
func (c client) feed(title string) string {
	c.t.Helper()
	base := feedstest.UniqueBlogBase()
	feedstest.MockWebFetch.SetBody(
		base+"/feed", "application/rss+xml", []byte(feedstest.RssXML(title)),
	)
	id := want[feedshttp.NewSubscription](c, created, post, "/subscriptions",
		body{"kind": "rss", "url": base + "/feed"}).ID
	// The first fetch goes on after the answer, and would undo what a test sets.
	require.Eventually(c.t, func() bool {
		var fetched bool
		err := feedstest.DB.QueryRow(c.t.Context(),
			"SELECT last_fetched_at IS NOT NULL FROM feeds.feeds WHERE id = $1", id,
		).Scan(&fetched)
		return err == nil && fetched
	}, 5*time.Second, 5*time.Millisecond)
	return id
}

func (c client) streamed() []string {
	c.t.Helper()
	var titles []string
	for _, item := range read[feedshttp.Stream](c, "/stream").Items {
		titles = append(titles, item.Title)
	}
	return titles
}

func (c client) listed(query string) []string {
	c.t.Helper()
	var titles []string
	for _, item := range read[feedshttp.Items](c, "/items"+query).Items {
		titles = append(titles, item.Title)
	}
	return titles
}
