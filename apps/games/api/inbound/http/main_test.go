package http_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	games "tools.xdoubleu.com/apps/games/api"
	"tools.xdoubleu.com/apps/games/api/internal/gamestest"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
)

const (
	ok       = http.StatusOK
	accepted = http.StatusAccepted
	gone     = http.StatusNoContent
	unknown  = http.StatusNotFound
	refused  = http.StatusUnprocessableEntity
)

type body map[string]any

//nolint:gochecknoglobals //needed for tests
var fixture gamestest.Fixture

func TestMain(m *testing.M) {
	fixture = gamestest.Setup()
	os.Exit(m.Run())
}

// client sends requests as the signed-in user.
type client struct {
	t   *testing.T
	url string
}

func newClient(t *testing.T) client {
	t.Helper()
	ts := httptest.NewServer(
		gatetest.BuildMux(games.Standalone{Games: fixture.App}),
	)
	t.Cleanup(ts.Close)
	fixture.SeedSteamData(t)
	return client{t: t, url: ts.URL + "/games"}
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
	return want[T](c, ok, http.MethodGet, path, nil)
}
