package alerts_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type alertsIngestKey struct {
	URL string `json:"url"`
}

type alertsIngestToken struct {
	Token string `json:"token"`
}

func TestIngestKeyComesFromPocketID(t *testing.T) {
	pocketID := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/api/oidc/token", r.URL.Path)
			require.NoError(t, r.ParseForm())
			assert.Equal(t, "authorization_code", r.Form.Get("grant_type"))
			assert.Equal(t, "alerts-ingest", r.Form.Get("client_id"))
			assert.Equal(t, "good", r.Form.Get("code"))
			assert.NotEmpty(t, r.Form.Get("code_verifier"))
			assert.Equal(t, "https://alerts.xdoubleu.com/settings/ingest/callback",
				r.Form.Get("redirect_uri"))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(
				`{"access_token":"key-123","token_type":"Bearer","expires_in":315525600}`,
			))
		}))
	defer pocketID.Close()
	t.Setenv("POCKET_ID_URL", "https://id.example")
	t.Setenv("POCKET_ID_ADDRESS", pocketID.URL)
	w := newWorld(t)

	status, resp := w.send(http.MethodPost, "/settings/ingest-key", "")
	require.Equal(t, http.StatusOK, status, resp)
	made := decode[alertsIngestKey](t, resp)
	at, err := url.Parse(made.URL)
	require.NoError(t, err)
	assert.Equal(t, "id.example", at.Host)
	assert.Equal(t, "/authorize", at.Path)
	query := at.Query()
	assert.Equal(t, "alerts-ingest", query.Get("client_id"))
	assert.Equal(t, "https://alerts.xdoubleu.com/settings/ingest/callback",
		query.Get("redirect_uri"))
	assert.Equal(t, "openid groups", query.Get("scope"))
	assert.Equal(t, "S256", query.Get("code_challenge_method"))
	assert.NotEmpty(t, query.Get("code_challenge"))
	state := query.Get("state")
	require.NotEmpty(t, state)

	finish := `{"state":"` + state + `","code":"good"}`
	// Someone else can't finish the visitor's ingest key.
	status, _ = w.sendAs("other-user", "alerts", http.MethodPost,
		"/settings/ingest-key/finish", finish)
	assert.Equal(t, http.StatusUnprocessableEntity, status)

	status, resp = w.send(http.MethodPost, "/settings/ingest-key/finish", finish)
	require.Equal(t, http.StatusOK, status, resp)
	key := decode[alertsIngestToken](t, resp)
	assert.Equal(t, "key-123", key.Token)

	// The answer works once.
	status, _ = w.send(http.MethodPost, "/settings/ingest-key/finish", finish)
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	status, _ = w.send(http.MethodPost, "/settings/ingest-key/finish",
		`{"state":"unknown","code":"good"}`)
	assert.Equal(t, http.StatusUnprocessableEntity, status)

	// The gate still needs someone signed in.
	status, _ = w.sendAs("", "", http.MethodPost, "/settings/ingest-key", "")
	assert.Equal(t, http.StatusUnauthorized, status)
}

func TestIngestKeyNeedsPocketID(t *testing.T) {
	t.Setenv("POCKET_ID_URL", "")
	t.Setenv("POCKET_ID_ADDRESS", "")
	w := newWorld(t)
	status, resp := w.send(http.MethodPost, "/settings/ingest-key", "")
	assert.Equal(t, http.StatusUnprocessableEntity, status, resp)
	status, _ = w.send(http.MethodPost, "/settings/ingest-key/finish",
		`{"state":"s","code":"c"}`)
	assert.Equal(t, http.StatusUnprocessableEntity, status)
}
