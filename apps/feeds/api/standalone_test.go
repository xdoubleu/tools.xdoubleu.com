package feeds_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	feeds "tools.xdoubleu.com/apps/feeds/api"
	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/service"
)

// serveAlone sends one request to Feeds as cmd/feeds runs it.
func serveAlone(t *testing.T, groups, body string) *httptest.ResponseRecorder {
	t.Helper()
	app := feeds.NewStandalone(
		t.Context(), feedstest.App.Logger, feedstest.DB, "mail.example.com")
	mux := http.NewServeMux()
	app.Routes("feeds",
		gate.New(mux, app.Logger, service.Visitor{}, access.Of("feeds")))

	req := httptest.NewRequestWithContext(t.Context(),
		http.MethodPost, "/feeds/subscriptions", strings.NewReader(body))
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
