package learningpaths_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	booksclient "tools.xdoubleu.com/common/api/clients/books"
	feedsclient "tools.xdoubleu.com/common/api/clients/feeds"
	"tools.xdoubleu.com/common/api/kit/database"
)

func TestHTTPPortsMapAnswersAndErrors(t *testing.T) {
	book := uuid.New()
	item := uuid.New()
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/books/people/p/library/" + book.String():
				_, _ = w.Write(
					[]byte(
						`{"title":"Dune","status":"read","progressPercent":100,"coverUrl":"c"}`,
					),
				)
			case "/books/people/p/library":
				_, _ = w.Write([]byte(`{"id":"` + book.String() + `"}`))
			case "/books/people/p/library/search":
				_, _ = w.Write(
					[]byte(`[{"id":"` + book.String() + `","title":"Dune"}]`),
				)
			case "/feeds/people/p/items/" + item.String():
				_, _ = w.Write(
					[]byte(
						`{"title":"Post","sourceUrl":"u","read":true,"bookmarked":true}`,
					),
				)
			case "/feeds/people/p/items/search":
				_, _ = w.Write(
					[]byte(`[{"id":"` + item.String() + `","title":"Post"}]`),
				)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}),
	)
	defer server.Close()
	books := learningpaths.HTTPBooks(booksclient.NewClient(server.URL, "key"))
	b, err := books.GetLibraryBook(t.Context(), "p", book)
	require.NoError(t, err)
	assert.Equal(t, "Dune", b.Title)
	assert.Equal(t, 100, b.ProgressPercent)
	id, err := books.EnsureLibraryBook(t.Context(), "p", "hardcover", "1", "read")
	require.NoError(t, err)
	assert.Equal(t, book, id)
	choices, err := books.SearchBooks(t.Context(), "p", "dune")
	require.NoError(t, err)
	require.Len(t, choices, 1)
	assert.Equal(t, book, choices[0].ID)
	_, err = books.GetLibraryBook(t.Context(), "p", uuid.New())
	require.ErrorIs(t, err, database.ErrResourceNotFound)
	_, err = books.EnsureLibraryBook(t.Context(), "p", "hardcover", "1", "read")
	require.NoError(t, err)

	feeds := learningpaths.HTTPFeeds(feedsclient.NewClient(server.URL, "key"))
	it, err := feeds.GetFeedItem(t.Context(), "p", item)
	require.NoError(t, err)
	assert.Equal(t, "Post", it.Title)
	choices, err = feeds.SearchFeedItems(t.Context(), "p", "post")
	require.NoError(t, err)
	require.Len(t, choices, 1)
	assert.Equal(t, item, choices[0].ID)
	_, err = feeds.GetFeedItem(t.Context(), "p", uuid.New())
	require.ErrorIs(t, err, database.ErrResourceNotFound)

	bad := learningpaths.HTTPBooks(booksclient.NewClient("http://127.0.0.1:1", "key"))
	_, err = bad.GetLibraryBook(t.Context(), "p", book)
	require.Error(t, err)
}
