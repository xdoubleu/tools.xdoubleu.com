package feeds_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/common/api/clients/feeds"
)

func TestClientAsksFeedsWithItsKey(t *testing.T) {
	item := uuid.New()
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "Bearer key", r.Header.Get("Authorization"))
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.URL.Path == "/feeds/people/p/items/"+item.String():
				_, _ = w.Write(
					[]byte(
						`{"title":"Post","sourceUrl":"https://x","read":true,"bookmarked":true}`,
					),
				)
			case r.URL.Path == "/feeds/people/p/items/search":
				assert.Equal(t, "post", r.URL.Query().Get("query"))
				_, _ = w.Write(
					[]byte(`[{"id":"` + item.String() + `","title":"Post"}]`),
				)
			default:
				http.NotFound(w, r)
			}
		}),
	)
	defer server.Close()
	client := feeds.NewClient(server.URL, "key")
	got, err := client.GetItem(t.Context(), "p", item)
	require.NoError(t, err)
	assert.Equal(t, "Post", got.Title)
	assert.True(t, got.Read)
	choices, err := client.SearchItems(t.Context(), "p", "post")
	require.NoError(t, err)
	require.Len(t, choices, 1)
	assert.Equal(t, item, choices[0].ID)
}

func TestClientRefusesWithoutKeyOrGoodAnswer(t *testing.T) {
	_, err := feeds.NewClient("http://127.0.0.1:1", "").
		GetItem(t.Context(), "p", uuid.New())
	require.ErrorIs(t, err, feeds.ErrNoKey)
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}),
	)
	defer server.Close()
	_, err = feeds.NewClient(server.URL, "key").GetItem(t.Context(), "p", uuid.New())
	require.ErrorIs(t, err, feeds.ErrNotFound)
	server.Close()
	server = httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}),
	)
	defer server.Close()
	_, err = feeds.NewClient(server.URL, "key").SearchItems(t.Context(), "p", "x")
	require.ErrorIs(t, err, feeds.ErrRefused)
}
