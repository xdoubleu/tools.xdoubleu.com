package http_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	taste "tools.xdoubleu.com/apps/taste/api"
	"tools.xdoubleu.com/apps/taste/api/internal/tastetest"
	"tools.xdoubleu.com/platform/api/consumption"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
)

const (
	me = tastetest.UserID

	ok          = http.StatusOK
	created     = http.StatusCreated
	gone        = http.StatusNoContent
	unknown     = http.StatusNotFound
	early       = http.StatusConflict
	refused     = http.StatusUnprocessableEntity
	tooSoon     = http.StatusTooManyRequests
	unavailable = http.StatusServiceUnavailable

	get  = http.MethodGet
	post = http.MethodPost
	put  = http.MethodPut
	del  = http.MethodDelete
)

type body map[string]any

func TestMain(m *testing.M) {
	tastetest.Setup()
	os.Exit(m.Run())
}

// client sends requests as one user.
type client struct {
	t   *testing.T
	url string
}

func serve(t *testing.T, app *taste.Taste) client {
	t.Helper()
	ts := httptest.NewServer(gatetest.BuildMux(taste.Standalone{Taste: app}))
	t.Cleanup(ts.Close)
	return client{t: t, url: ts.URL + "/taste"}
}

// newClient sends requests as me, who read a book and has no profile yet, and
// returns the app to write one with.
func newClient(t *testing.T) (client, *taste.Taste) {
	t.Helper()
	app, _ := tastetest.RecsApp(t, sharedmocks.NewMockedAdminAuthService(me))
	return serve(t, app), app
}

// withPicks is newClient, after a profile and its picks were written.
func withPicks(t *testing.T) client {
	t.Helper()
	c, app := newClient(t)
	require.Equal(t, gone, c.status(post, "/profile/refresh", nil))
	require.NoError(t, app.GenerateProfilesNow(t.Context()))
	return c
}

// familyList puts me in a new family, and returns what its list goes by.
func familyList(t *testing.T) string {
	t.Helper()
	var id uuid.UUID
	require.NoError(t, tastetest.DB.QueryRow(t.Context(),
		"INSERT INTO global.families DEFAULT VALUES RETURNING id").Scan(&id))
	_, err := tastetest.DB.Exec(t.Context(), `
		INSERT INTO global.family_members (user_id, family_id) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET family_id = excluded.family_id`, me, id)
	require.NoError(t, err)
	return consumption.SharedSubject(id)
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
