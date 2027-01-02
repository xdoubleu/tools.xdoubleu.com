package http_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	books "tools.xdoubleu.com/apps/books/api"
	bookshttp "tools.xdoubleu.com/apps/books/api/inbound/http"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
)

// kobo connects a Kobo of this user with a token of its own.
func kobo(t *testing.T, userID string) (string, string) {
	t.Helper()
	id, token := uuid.NewString(), "token-"+uuid.NewString()
	_, err := testDB.Exec(t.Context(), `INSERT INTO books.kobo_devices
		(id, user_id, name, serial, device_id) VALUES ($1, $2, 'Libra', '', $3)`,
		id, userID, token)
	require.NoError(t, err)
	return id, token
}

// asks sends what the Kobo itself sends when it starts, to where it syncs.
func asks(t *testing.T, sync, token string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), get,
		sync+"/books/kobo/"+token+"/v1/initialization", nil)
	require.NoError(t, err)
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("X-Kobo-Deviceid", token)
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	require.Equal(t, ok, res.StatusCode)
}

// withSync serves the plain HTTP API, and the sync of the Kobos beside it on the
// same services: the log is in their memory.
func withSync(t *testing.T, userID string) (client, string) {
	t.Helper()
	app := appOf(sharedmocks.NewMockedAuthService(userID))
	api := httptest.NewServer(gatetest.BuildMux(books.Standalone{Books: app}))
	t.Cleanup(api.Close)
	sync := httptest.NewServer(gatetest.BuildMux(app))
	t.Cleanup(sync.Close)
	return client{t: t, url: api.URL + "/books"}, sync.URL
}

func TestKoboLog(t *testing.T) {
	me := uuid.NewString()
	c, sync := withSync(t, me)
	id, token := kobo(t, me)
	device := "/kobo/devices/" + id
	logging := func() bool {
		devices := read[[]bookshttp.Device](c, "/kobo/devices")
		require.Len(t, devices, 1)
		return devices[0].Logging
	}

	assert.False(t, logging())
	asks(t, sync, token)
	assert.Empty(t, read[[]bookshttp.KoboLogEntry](c, device+"/log"))

	c.does(put, device+"/logging", nil)
	assert.True(t, logging())
	asks(t, sync, token)

	// The entry is added once the answer is sent.
	var entries []bookshttp.KoboLogEntry
	require.Eventually(t, func() bool {
		entries = read[[]bookshttp.KoboLogEntry](c, device+"/log")
		return len(entries) == 1
	}, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, get, entries[0].Method)
	assert.Equal(t, ok, entries[0].Status)
	assert.Contains(t, entries[0].ResponseBody, "/books/kobo/redacted/v1/library/sync")
	_, raw := c.send(get, device+"/log", nil)
	assert.NotContains(t, raw, token)

	c.does(del, device+"/log", nil)
	assert.True(t, logging(), "clearing leaves logging on")
	assert.Empty(t, read[[]bookshttp.KoboLogEntry](c, device+"/log"))
	asks(t, sync, token)
	require.Eventually(t, func() bool {
		return len(read[[]bookshttp.KoboLogEntry](c, device+"/log")) == 1
	}, 5*time.Second, 10*time.Millisecond)

	c.does(del, device+"/logging", nil)
	assert.False(t, logging())
	assert.Empty(t, read[[]bookshttp.KoboLogEntry](c, device+"/log"))
}

func TestKoboLogOfSomeoneElse(t *testing.T) {
	id, _ := kobo(t, uuid.NewString())
	c := newClient(t)

	for _, device := range []string{id, uuid.NewString(), "none"} {
		base := "/kobo/devices/" + device
		assert.Equal(t, unknown, c.status(get, base+"/log", nil))
		assert.Equal(t, unknown, c.status(del, base+"/log", nil))
		assert.Equal(t, unknown, c.status(put, base+"/logging", nil))
		assert.Equal(t, unknown, c.status(del, base+"/logging", nil))
	}
}

// The path that comes back is what the Kobo gets, and lets it in.
func TestConnectKobo(t *testing.T) {
	pocketID := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/api/oidc/token", r.URL.Path)
			require.NoError(t, r.ParseForm())
			assert.Equal(t, "kobo", r.Form.Get("client_id"))
			assert.Equal(t, "good", r.Form.Get("code"))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(
				[]byte(`{"access_token":"key-123","token_type":"Bearer","expires_in":31536000}`),
			)
		},
	))
	defer pocketID.Close()
	t.Setenv("POCKET_ID_URL", "https://id.example")
	t.Setenv("POCKET_ID_ADDRESS", pocketID.URL)
	me := uuid.NewString()
	c, sync := withSync(t, me)

	status, raw := c.send(post, "/kobo/key",
		map[string]string{"name": "Libra", "serial": "N1"})
	require.Equal(t, ok, status, raw)
	var start bookshttp.KoboKey
	require.NoError(t, json.Unmarshal([]byte(raw), &start))
	at, err := url.Parse(start.URL)
	require.NoError(t, err)
	assert.Equal(t, "id.example", at.Host)
	assert.Equal(t, "kobo", at.Query().Get("client_id"))
	state := at.Query().Get("state")
	require.NotEmpty(t, state)

	status, raw = c.send(post, "/kobo/key/finish",
		map[string]string{"state": state, "code": "good"})
	require.Equal(t, ok, status, raw)
	var made bookshttp.Connected
	require.NoError(t, json.Unmarshal([]byte(raw), &made))

	token, found := strings.CutPrefix(made.Path, "/books/kobo/")
	require.True(t, found, made.Path)
	assert.Equal(t, "N1", made.Serial)
	asks(t, sync, token)

	devices := read[[]bookshttp.Device](c, "/kobo/devices")
	require.Len(t, devices, 1)
	assert.Equal(t, made.ID, devices[0].ID)
	assert.Equal(t, "N1", devices[0].Serial)

	// The answer works once.
	assert.Equal(t, refused, c.status(post, "/kobo/key/finish",
		map[string]string{"state": state, "code": "good"}))
	nameless := c.status(post, "/kobo/key", map[string]string{"name": ""})
	assert.Equal(t, http.StatusUnprocessableEntity, nameless)
}

// The key for the Kobo Gateway's updates is a Pocket ID key shown once.
func TestConnectKoboHelper(t *testing.T) {
	pocketID := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/api/oidc/token", r.URL.Path)
			require.NoError(t, r.ParseForm())
			assert.Equal(t, "kobo-gateway", r.Form.Get("client_id"))
			assert.Equal(t, "good", r.Form.Get("code"))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(
				`{"access_token":"gateway-key-123","token_type":"Bearer","expires_in":31536000}`,
			))
		},
	))
	defer pocketID.Close()
	t.Setenv("POCKET_ID_URL", "https://id.example")
	t.Setenv("POCKET_ID_ADDRESS", pocketID.URL)
	me := uuid.NewString()
	c, _ := withSync(t, me)

	status, raw := c.send(post, "/kobo-gateway/key", nil)
	require.Equal(t, ok, status, raw)
	var start bookshttp.KoboGatewayKey
	require.NoError(t, json.Unmarshal([]byte(raw), &start))
	at, err := url.Parse(start.URL)
	require.NoError(t, err)
	assert.Equal(t, "id.example", at.Host)
	assert.Equal(t, "kobo-gateway", at.Query().Get("client_id"))
	state := at.Query().Get("state")
	require.NotEmpty(t, state)

	status, raw = c.send(post, "/kobo-gateway/key/finish",
		map[string]string{"state": state, "code": "good"})
	require.Equal(t, ok, status, raw)
	var made bookshttp.KoboGatewayToken
	require.NoError(t, json.Unmarshal([]byte(raw), &made))
	assert.Equal(t, "gateway-key-123", made.Token)

	// The answer works once.
	assert.Equal(t, refused, c.status(post, "/kobo-gateway/key/finish",
		map[string]string{"state": state, "code": "good"}))
}
