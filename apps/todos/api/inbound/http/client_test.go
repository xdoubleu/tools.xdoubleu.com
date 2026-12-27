package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	todoshttp "tools.xdoubleu.com/apps/todos/api/inbound/http"
	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
)

const (
	otherUserID = "9b2c1a52-0f0e-4d57-8a2e-2f4a6f3c1d10"

	ok       = http.StatusOK
	created  = http.StatusCreated
	gone     = http.StatusNoContent
	unknown  = http.StatusNotFound
	conflict = http.StatusConflict
	refused  = http.StatusUnprocessableEntity
)

type body map[string]any

// client sends requests as the signed-in user.
type client struct {
	t   *testing.T
	url string
}

func newClient(t *testing.T) client {
	t.Helper()
	ts := httptest.NewServer(getRoutes())
	t.Cleanup(ts.Close)
	todostest.Clean(t, testDB)
	return client{t: t, url: ts.URL + "/todos"}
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
	req, err := http.NewRequest(method, c.url+path, sent)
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

func (c client) create(in body) todoshttp.Task {
	c.t.Helper()
	return want[todoshttp.Task](c, created, http.MethodPost, "/tasks", in)
}

func (c client) task(id string) todoshttp.Task {
	c.t.Helper()
	return want[todoshttp.Task](c, ok, http.MethodGet, "/tasks/"+id, nil)
}

func (c client) list(query string) []string {
	c.t.Helper()
	tasks := want[[]todoshttp.Task](c, ok, http.MethodGet, "/tasks"+query, nil)
	ids := make([]string, len(tasks))
	for i, task := range tasks {
		ids[i] = task.ID
	}
	return ids
}

func (c client) setDone(id string, done bool) todoshttp.Task {
	c.t.Helper()
	return want[todoshttp.Task](
		c, ok, http.MethodPut, "/tasks/"+id+"/done", body{"done": done},
	)
}

func (c client) newTag(kind, name string) todoshttp.Tag {
	c.t.Helper()
	return want[todoshttp.Tag](
		c, created, http.MethodPost, "/"+kind, body{"name": name},
	)
}

func (c client) tags(kind string) []todoshttp.Tag {
	c.t.Helper()
	return want[[]todoshttp.Tag](c, ok, http.MethodGet, "/"+kind, nil)
}

// day is the day offset from today, as the API writes it.
func day(offset int) string { return todostest.Date(offset) }

func written(t *testing.T, d *todoshttp.Day) string {
	t.Helper()
	if d == nil {
		return ""
	}
	raw, err := d.MarshalText()
	require.NoError(t, err)
	return string(raw)
}

// foreign adds a row of another user to a table, and returns its ID.
func foreign(t *testing.T, table, column string) string {
	t.Helper()
	var id string
	require.NoError(t, testDB.QueryRow(context.Background(),
		"INSERT INTO todos."+table+" (owner_user_id, "+column+
			") VALUES ($1, 'x') RETURNING id::text", otherUserID).Scan(&id))
	t.Cleanup(func() {
		_, err := testDB.Exec(context.Background(),
			"DELETE FROM todos."+table+" WHERE owner_user_id = $1", otherUserID)
		require.NoError(t, err)
	})
	return id
}
