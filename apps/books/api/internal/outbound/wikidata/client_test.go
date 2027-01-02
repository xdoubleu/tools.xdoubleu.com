package wikidata_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/outbound/wikidata"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/common/api/kit/logging"
)

const (
	novelSeries = "http://www.wikidata.org/entity/Q1667921"
	collection  = "http://www.wikidata.org/entity/Q277759"

	creativeSeries = "http://www.wikidata.org/entity/Q7725310"
)

func binding(isbn, label, ordinal, class string) map[string]any {
	row := map[string]any{
		"seriesLabel": map[string]any{"value": label},
		"class":       map[string]any{"value": class},
	}
	if isbn != "" {
		row["raw"] = map[string]any{"value": isbn}
	}
	if ordinal != "" {
		row["ordinal"] = map[string]any{"value": ordinal}
	}
	return row
}

func bindings(rows ...map[string]any) string {
	out, _ := json.Marshal(map[string]any{
		"results": map[string]any{"bindings": rows},
	})
	return string(out)
}

func serve(
	t *testing.T,
	status int,
	body string,
	gotQuery *string,
) services.SeriesLookup {
	t.Helper()
	srv := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if gotQuery != nil {
				*gotQuery = r.URL.Query().Get("query")
			}
			assert.Contains(t, r.UserAgent(), "tools.xdoubleu.com")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}),
	)
	t.Cleanup(srv.Close)
	wikidata.SetEndpoint(srv.URL)
	return wikidata.New(logging.NewNopLogger())
}

func TestSeriesByISBN13_KeepsLiterarySeriesOnly(t *testing.T) {
	var q string
	c := serve(t, http.StatusOK, bindings(
		binding("978-0-14-143951-8", "Penguin Classics", "", collection),
		binding("978-0-7475-3274-3", "Harry Potter", "1", novelSeries),
		binding("978-0-7475-3274-3", "Other", "", novelSeries),
		binding("978-0-00-000000-2", "Unordered", "x", creativeSeries),
	), &q)

	got, err := c.SeriesByISBN13(
		context.Background(),
		[]string{"9780141439518", "9780747532743"},
	)
	require.NoError(t, err)

	assert.Contains(t, q, `"978-0-14-143951-8"`)
	assert.Contains(t, q, `"978-0-7475-3274-3"`)
	assert.NotContains(t, q, "REPLACE")
	assert.NotContains(t, got, "9780141439518")
	require.Contains(t, got, "9780747532743")
	assert.Equal(t, "Harry Potter", got["9780747532743"].Name)
	require.NotNil(t, got["9780747532743"].Position)
	assert.InDelta(t, 1.0, *got["9780747532743"].Position, 0)
	assert.Nil(t, got["9780000000002"].Position)
}

func TestSeriesByISBN13_Empty(t *testing.T) {
	got, err := wikidata.New(logging.NewNopLogger()).
		SeriesByISBN13(context.Background(), nil)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestSeriesByISBN13_HTTPError(t *testing.T) {
	c := serve(t, http.StatusBadRequest, "bad query", nil)
	_, err := c.SeriesByISBN13(context.Background(), []string{"9780747532743"})
	require.ErrorContains(t, err, "400")
}

func TestSeriesByISBN13_BadJSON(t *testing.T) {
	c := serve(t, http.StatusOK, "not json", nil)
	_, err := c.SeriesByISBN13(context.Background(), []string{"9780747532743"})
	require.Error(t, err)
}

func TestSeriesByTitleAuthor(t *testing.T) {
	var q string
	c := serve(t, http.StatusOK, bindings(
		binding("", "Discworld", "4", novelSeries),
	), &q)

	got, err := c.SeriesByTitleAuthor(
		context.Background(),
		`Mort "x"`,
		"Terry Pratchett",
	)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "Discworld", got.Name)
	assert.Contains(t, q, `"Mort \"x\""@en`)
}

func TestSeriesByTitleAuthor_NoMatch(t *testing.T) {
	c := serve(t, http.StatusOK, `{"results":{"bindings":[]}}`, nil)
	got, err := c.SeriesByTitleAuthor(context.Background(), "Hamlet", "Shakespeare")
	require.NoError(t, err)
	assert.Nil(t, got)

	got, err = c.SeriesByTitleAuthor(context.Background(), "", "x")
	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestSeriesByISBN13_IgnoresMalformedISBN(t *testing.T) {
	var q string
	c := serve(t, http.StatusOK, bindings(), &q)

	got, err := c.SeriesByISBN13(context.Background(), []string{"123"})

	require.NoError(t, err)
	assert.Empty(t, got)
}
