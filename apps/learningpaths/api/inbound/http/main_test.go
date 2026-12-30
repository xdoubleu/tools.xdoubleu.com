//nolint:exhaustruct // sparse fixtures
package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	lphttp "tools.xdoubleu.com/apps/learningpaths/api/inbound/http"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/testhelper"
)

const (
	ok          = http.StatusOK
	created     = http.StatusCreated
	gone        = http.StatusNoContent
	unknown     = http.StatusNotFound
	refused     = http.StatusUnprocessableEntity
	unavailable = http.StatusServiceUnavailable
	broken      = http.StatusInternalServerError

	get  = http.MethodGet
	post = http.MethodPost
	put  = http.MethodPut
	del  = http.MethodDelete
)

type body map[string]any

//nolint:gochecknoglobals //needed for tests
var testDB *pgxpool.Pool

func TestMain(m *testing.M) {
	cfg := testhelper.NewTestConfig()
	testDB = testhelper.ConnectTestDB(cfg.DBDsn)
	app := newApp("migrations", elsewhere{}.ports())
	if err := app.ApplyMigrations(context.Background(), testDB); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func newApp(
	user string, ports learningpaths.Elsewhere,
) learningpaths.Standalone {
	return learningpaths.NewStandalone(
		context.Background(), sharedmocks.NewMockedAuthService(user),
		logging.NewNopLogger(), testDB, config.Config{}, ports,
	)
}

// client sends requests as one user.
type client struct {
	t   *testing.T
	url string
}

func serve(t *testing.T, user string, with elsewhere) client {
	t.Helper()
	ts := httptest.NewServer(gatetest.BuildMux(newApp(user, with.ports())))
	t.Cleanup(ts.Close)
	return client{t: t, url: ts.URL + "/learningpaths"}
}

// newUser is someone with no paths yet.
func newUser() string { return uuid.NewString() }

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

func (c client) add(fields body) string {
	c.t.Helper()
	return want[lphttp.Created](c, created, post, "/paths", fields).ID
}

func (c client) read(id string) lphttp.Path {
	c.t.Helper()
	return want[lphttp.Path](c, ok, get, "/paths/"+id, nil)
}

func (c client) todoist() lphttp.Todoist {
	c.t.Helper()
	return want[lphttp.Todoist](c, ok, get, "/todoist", nil)
}

func path(title string, modules ...body) body {
	return body{
		"title": title, "goal": "", "routine": "",
		"modules": append([]body{}, modules...), "resources": []body{},
	}
}

func module(title string, items ...body) body {
	return body{"title": title, "items": append([]body{}, items...)}
}

func item(kind, description string) body {
	return body{"type": kind, "description": description}
}
