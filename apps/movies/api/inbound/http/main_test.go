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

	movies "tools.xdoubleu.com/apps/movies/api"
	movieshttp "tools.xdoubleu.com/apps/movies/api/inbound/http"
	"tools.xdoubleu.com/apps/movies/api/internal/movietest"
	"tools.xdoubleu.com/apps/movies/api/internal/services"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/consumption"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
)

const (
	me      = "movies-http-user"
	partner = "movies-http-partner"

	ok          = http.StatusOK
	created     = http.StatusCreated
	gone        = http.StatusNoContent
	unknown     = http.StatusNotFound
	refused     = http.StatusUnprocessableEntity
	unavailable = http.StatusServiceUnavailable

	get  = http.MethodGet
	post = http.MethodPost
	put  = http.MethodPut
	del  = http.MethodDelete

	matrix      = 603
	breakingBad = 1396
)

type body map[string]any

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

func TestMain(m *testing.M) {
	testDB = movietest.Migrate()
	os.Exit(m.Run())
}

// client sends requests as one user.
type client struct {
	t   *testing.T
	url string
}

func serve(t *testing.T, user string, catalog services.Catalog) client {
	t.Helper()
	ts := httptest.NewServer(gatetest.BuildMux(
		movies.Standalone{Movies: movietest.NewApp(testDB, user, catalog)},
	))
	t.Cleanup(ts.Close)
	return client{t: t, url: ts.URL + "/movies"}
}

// newClient sends requests as me, with nothing on my list or that of my family,
// which partner is in too.
func newClient(t *testing.T) client {
	t.Helper()
	var family uuid.UUID
	require.NoError(t, testDB.QueryRow(t.Context(),
		"INSERT INTO global.families DEFAULT VALUES RETURNING id").Scan(&family))
	for _, user := range []string{me, partner} {
		_, err := testDB.Exec(t.Context(), `
			INSERT INTO global.family_members (user_id, family_id) VALUES ($1, $2)
			ON CONFLICT (user_id) DO UPDATE SET family_id = excluded.family_id`,
			user, family)
		require.NoError(t, err)
	}
	for _, owner := range []string{me, partner, consumption.SharedSubject(family)} {
		_, err := testDB.Exec(t.Context(),
			"DELETE FROM movies.user_titles WHERE user_id = $1", owner)
		require.NoError(t, err)
	}
	return serve(t, me, movietest.TMDB{})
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

// change sends a change to a title, and returns the title after.
func (c client) change(method, path string, in any) movieshttp.Detail {
	c.t.Helper()
	status := ok
	if method == post {
		status = created
	}
	return want[movieshttp.Detail](c, status, method, path, in)
}

func (c client) add(kind string, id int, status string) movieshttp.Detail {
	c.t.Helper()
	return c.change(post, "/titles",
		body{"type": kind, "tmdbId": id, "status": status})
}

// names lists the titles of a list.
func (c client) names(query string) []string {
	c.t.Helper()
	page := read[movieshttp.Titles](c, "/titles"+query)
	names := make([]string, len(page.Titles))
	for i, title := range page.Titles {
		names[i] = title.Title
	}
	return names
}
