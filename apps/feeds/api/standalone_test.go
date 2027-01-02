package feeds_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	feeds "tools.xdoubleu.com/apps/feeds/api"
	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	"tools.xdoubleu.com/common/api/access"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/gate"
	"tools.xdoubleu.com/common/api/service"
)

// standalone is Feeds as apps/feeds/api/cmd runs it.
func standalone(t *testing.T) feeds.Standalone {
	t.Helper()
	//nolint:exhaustruct // what apps/feeds/api/cmd sets
	return feeds.NewStandalone(t.Context(), feedstest.App.Logger, feedstest.DB,
		config.Config{
			EmailInboundDomain: "mail.example.com",
			EmailInboundSecret: feedstest.EmailWebhookSecret(),
			ResendAPIKey:       "test-resend-key",
		}, &feedstest.Mail{})
}

// serveAlone sends one request to Feeds as apps/feeds/api/cmd runs it.
func serveAlone(t *testing.T, groups, body string) *httptest.ResponseRecorder {
	t.Helper()
	app := standalone(t)
	mux := http.NewServeMux()
	app.Routes("feeds",
		gate.New(mux, app.Logger, service.Visitor{}, access.Of("feeds")))

	req := httptest.NewRequestWithContext(t.Context(),
		http.MethodPost, "/subscriptions", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-Id", feedstest.UserID)
	req.Header.Set("X-User-Groups", groups)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestStandaloneIsForItsUsers(t *testing.T) {
	letter := `{"kind": "email"}`
	assert.Equal(t, http.StatusForbidden, serveAlone(t, "movies", letter).Code)
	created := serveAlone(t, "feeds", letter)
	assert.Equal(t, http.StatusCreated, created.Code)
	assert.Contains(t, created.Body.String(), "@mail.example.com")
}

// An address someone typed never leads into the network the program runs in.
func TestStandaloneStaysOutOfItsOwnNetwork(t *testing.T) {
	asked := false
	inside := httptest.NewServer(http.HandlerFunc(
		func(http.ResponseWriter, *http.Request) { asked = true }))
	t.Cleanup(inside.Close)

	for _, kind := range []string{"rss", "site"} {
		refused := serveAlone(t, "feeds",
			`{"kind": "`+kind+`", "url": "`+inside.URL+`"}`)
		assert.Equal(t, http.StatusUnprocessableEntity, refused.Code)
	}
	assert.False(t, asked)
}

// Newsletters come from a sender without an account; its signature is what counts.
func TestStandaloneTakesNewslettersInBySignature(t *testing.T) {
	app := standalone(t)
	mux := http.NewServeMux()
	app.Routes("feeds",
		gate.New(mux, app.Logger, service.Visitor{}, access.Of("feeds")))
	req := httptest.NewRequestWithContext(t.Context(),
		http.MethodPost, "/email/inbound", strings.NewReader("{}"))
	req.Header.Set("Svix-Id", "msg_1")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

// Only the admin group sees everyone's feeds that fail.
func TestStandaloneShowsFailingFeedsToItsAdmins(t *testing.T) {
	app := standalone(t)
	mux := http.NewServeMux()
	app.Routes("feeds",
		gate.New(mux, app.Logger, service.Visitor{}, access.Of("feeds")))
	for groups, status := range map[string]int{
		"feeds": http.StatusForbidden, "feeds,feeds_admin": http.StatusOK,
	} {
		req := httptest.NewRequestWithContext(t.Context(),
			http.MethodGet, "/unhealthy", nil)
		req.Header.Set("X-User-Id", feedstest.UserID)
		req.Header.Set("X-User-Groups", groups)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		assert.Equal(t, status, rec.Code, groups)
	}
}
