package wikidata_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/games/api/internal/outbound/wikidata"
	"tools.xdoubleu.com/apps/games/api/internal/services"
)

const sparqlBody = `{"results":{"bindings":[
 {"id":{"value":"10"},"item":{"value":"http://www.wikidata.org/entity/Q1"}},
 {"id":{"value":"10"},"item":{"value":"http://www.wikidata.org/entity/Q1"},
  "series":{"value":"http://www.wikidata.org/entity/Q9"},
  "seriesLabel":{"value":"Half-Life"},"pos":{"value":"2"}},
 {"id":{"value":"10"},"item":{"value":"http://www.wikidata.org/entity/Q1"},
  "series":{"value":"http://www.wikidata.org/entity/Q8"},
  "seriesLabel":{"value":"Other"},"pos":{"value":"7"}},
 {"id":{"value":"20"},"item":{"value":"http://www.wikidata.org/entity/Q2"}},
 {"id":{"value":"bad"}}
]}}`

func TestSeriesBySteamID(t *testing.T) {
	var query, agent string
	srv := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			query = r.URL.Query().Get("query")
			agent = r.UserAgent()
			_, _ = w.Write([]byte(sparqlBody))
		}),
	)
	defer srv.Close()

	got, err := wikidata.New(srv.URL).SeriesBySteamID(t.Context(), []int{10, 20, 30})
	require.NoError(t, err)

	assert.Contains(t, query, `VALUES ?id { "10" "20" "30" }`)
	assert.Contains(t, agent, "tools.xdoubleu.com")
	assert.Equal(t, services.SeriesEntry{
		SteamAppID:  10,
		QID:         "Q1",
		SeriesQID:   "Q9",
		SeriesLabel: "Half-Life",
		Position:    "2",
	}, got[10])
	assert.Equal(t, services.SeriesEntry{
		SteamAppID: 20, QID: "Q2", SeriesQID: "", SeriesLabel: "", Position: "",
	}, got[20])
	assert.NotContains(t, got, 30)
}

func TestSeriesBySteamIDEmpty(t *testing.T) {
	got, err := wikidata.New("http://unused.invalid").SeriesBySteamID(t.Context(), nil)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestSeriesBySteamIDRetriesAfterRetryAfter(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if calls.Add(1) == 1 {
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			_, _ = w.Write([]byte(`{"results":{"bindings":[]}}`))
		}),
	)
	defer srv.Close()

	_, err := wikidata.New(srv.URL).SeriesBySteamID(t.Context(), []int{1})
	require.NoError(t, err)
	assert.EqualValues(t, 2, calls.Load())
}

func TestSeriesBySteamIDErrors(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{
		"status": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
		},
		"json": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("nope"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(h)
			defer srv.Close()
			_, err := wikidata.New(srv.URL).SeriesBySteamID(t.Context(), []int{1})
			require.Error(t, err)
			assert.True(t, strings.Contains(err.Error(), "wikidata"))
		})
	}
}
