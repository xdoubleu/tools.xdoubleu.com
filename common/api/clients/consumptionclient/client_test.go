package consumptionclient_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/common/api/clients/consumptionclient"
	"tools.xdoubleu.com/common/api/consumption"
)

func route(
	mux *http.ServeMux, pattern string, h http.HandlerFunc,
) {
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		h(w, r)
	})
}

func serve(t *testing.T, register func(*http.ServeMux)) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	register(mux)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts
}

func TestClientReads(t *testing.T) {
	ctx := t.Context()
	ts := serve(t, func(mux *http.ServeMux) {
		route(mux, "GET /people/{id}/consumption",
			func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "u1", r.PathValue("id"))
				//nolint:exhaustruct // only the fields checked matter
				_ = json.NewEncoder(w).Encode([]consumption.Event{{
					Domain: consumption.DomainBooks, ItemID: "b1", Title: "A book",
				}})
			})
		route(mux, "GET /people/{id}/backlog",
			func(w http.ResponseWriter, _ *http.Request) {
				//nolint:exhaustruct // only the fields checked matter
				_ = json.NewEncoder(w).Encode([]consumption.BacklogItem{{
					Domain: consumption.DomainBooks, ItemID: "b1", Title: "A book",
				}})
			})
		route(mux, "GET /movies/shared-subjects",
			func(w http.ResponseWriter, _ *http.Request) {
				_ = json.NewEncoder(w).Encode([]string{"family:123"})
			})
		route(mux, "GET /people/{id}/books/find",
			func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "Dune", r.URL.Query().Get("title"))
				assert.Equal(t, "Herbert", r.URL.Query().Get("author"))
				//nolint:exhaustruct // only the fields checked matter
				_ = json.NewEncoder(w).Encode(&consumption.CatalogMatch{
					Ref: "hardcover:1", Title: "Dune",
				})
			})
		route(mux, "GET /people/{id}/movies/find",
			func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "movie", r.URL.Query().Get("mediaType"))
				assert.Equal(t, "Dune", r.URL.Query().Get("title"))
				assert.Equal(t, "2021", r.URL.Query().Get("year"))
				w.WriteHeader(http.StatusNoContent)
			})
	})
	c := consumptionclient.NewClient("books", ts.URL, "key")
	assert.Equal(t, "books", c.GetName())

	events, err := c.ListConsumption(ctx, "u1")
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, "A book", events[0].Title)

	backlog, err := c.ListBacklog(ctx, "u1")
	require.NoError(t, err)
	require.Len(t, backlog, 1)

	subjects, err := c.ListSharedSubjects(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"family:123"}, subjects)

	match, err := c.FindBook(ctx, "u1", "Dune", "Herbert")
	require.NoError(t, err)
	require.NotNil(t, match)
	assert.Equal(t, "hardcover:1", match.Ref)

	match, err = c.FindTitle(ctx, "u1", "movie", "Dune", 2021)
	require.NoError(t, err)
	assert.Nil(t, match)

	feeds := consumptionclient.NewClient("feeds", ts.URL, "key")
	_, err = feeds.FindSource(ctx, "u1", "Dune", "https://dune.example")
	require.Error(t, err)
}

func TestClientWrites(t *testing.T) {
	ctx := t.Context()
	ts := serve(t, func(mux *http.ServeMux) {
		route(mux, "PUT /people/{id}/books/want",
			func(w http.ResponseWriter, r *http.Request) {
				var body map[string]string
				require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				assert.Equal(t, map[string]string{"ref": "hardcover:1"}, body)
				w.WriteHeader(http.StatusNoContent)
			})
		route(mux, "PUT /people/{id}/movies/want",
			func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})
		route(mux, "PUT /people/{id}/books/seen",
			func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				assert.Equal(t, "hardcover:1", body["ref"])
				assert.InDelta(t, 4, body["rating"], 0)
				w.WriteHeader(http.StatusNoContent)
			})
		route(mux, "PUT /people/{id}/movies/seen",
			func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})
	})
	c := consumptionclient.NewClient("books", ts.URL, "key")
	require.NoError(t, c.WantBook(ctx, "u1", "hardcover:1"))
	require.NoError(t, c.WantTitle(ctx, "u1", "movie:1"))
	//nolint:exhaustruct // UnknownDate is optional
	require.NoError(t, c.MarkBookSeen(ctx, "u1", "hardcover:1",
		consumption.Seen{Rating: 4}))
	//nolint:exhaustruct // UnknownDate is optional
	require.NoError(t, c.MarkTitleSeen(ctx, "u1", "movie:1",
		consumption.Seen{Rating: 5}))
}

func TestClientErrors(t *testing.T) {
	ctx := t.Context()
	ts := serve(t, func(mux *http.ServeMux) {
		route(mux, "GET /people/{id}/consumption",
			func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, "{")
			})
		route(mux, "GET /people/{id}/books/find",
			func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusBadRequest)
			})
		route(mux, "PUT /people/{id}/books/want",
			func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusBadRequest)
			})
	})
	noKey := consumptionclient.NewClient("books", ts.URL, "")
	_, err := noKey.ListConsumption(ctx, "u1")
	require.Error(t, err)
	require.Error(t, noKey.WantBook(ctx, "u1", "x"))

	wrong := consumptionclient.NewClient("books", ts.URL, "wrong")
	_, err = wrong.ListConsumption(ctx, "u1")
	require.Error(t, err)
	require.Error(t, wrong.WantBook(ctx, "u1", "x"))

	c := consumptionclient.NewClient("books", ts.URL, "key")
	_, err = c.ListConsumption(ctx, "u1")
	require.Error(t, err)
	_, err = c.FindBook(ctx, "u1", "Dune", "Herbert")
	require.Error(t, err)
	require.Error(t, c.WantBook(ctx, "u1", "x"))

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = c.ListConsumption(cancelled, "u1")
	require.Error(t, err)
}
