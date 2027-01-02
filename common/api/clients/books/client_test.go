package books_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/common/api/clients/books"
)

func TestClientAsksBooksWithItsKey(t *testing.T) {
	const person = "person"
	book := uuid.New()
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "Bearer key", r.Header.Get("Authorization"))
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet &&
				r.URL.Path == "/books/people/person/library/"+book.String():
				_, _ = w.Write(
					[]byte(
						`{"title":"Dune","status":"read","progressPercent":100,"coverUrl":""}`,
					),
				)
			case r.Method == http.MethodPost && r.URL.Path == "/books/people/person/library":
				var body map[string]string
				require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				assert.NotEmpty(t, body["provider"])
				_, _ = w.Write([]byte(`{"id":"` + book.String() + `"}`))
			case r.Method == http.MethodGet &&
				r.URL.Path == "/books/people/person/library/search":
				assert.Equal(t, "dune", r.URL.Query().Get("query"))
				_, _ = w.Write(
					[]byte(`[{"id":"` + book.String() + `","title":"Dune"}]`),
				)
			case r.Method == http.MethodGet && r.URL.Path == "/books/people/person/library/gone":
				w.WriteHeader(http.StatusNotFound)
			default:
				http.NotFound(w, r)
			}
		}),
	)
	defer server.Close()
	client := books.NewClient(server.URL, "key")
	found, err := client.GetLibraryBook(t.Context(), person, book)
	require.NoError(t, err)
	assert.Equal(t, "Dune", found.Title)
	id, err := client.EnsureLibraryBook(
		t.Context(),
		person,
		"hardcover",
		"1",
		"to-read",
	)
	require.NoError(t, err)
	assert.Equal(t, book, id)
	choices, err := client.SearchLibrary(t.Context(), person, "dune")
	require.NoError(t, err)
	require.Len(t, choices, 1)
	assert.Equal(t, book, choices[0].ID)
	_, err = client.EnsureLibraryBook(t.Context(), person, "x", "1", "to-read")
	require.NoError(t, err)
}

func TestClientRefusesWithoutKeyOrGoodAnswer(t *testing.T) {
	_, err := books.NewClient("http://127.0.0.1:1", "").
		GetLibraryBook(t.Context(), "p", uuid.New())
	require.ErrorIs(t, err, books.ErrNoKey)
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}),
	)
	defer server.Close()
	_, err = books.NewClient(server.URL, "key").
		GetLibraryBook(t.Context(), "p", uuid.New())
	require.ErrorIs(t, err, books.ErrNotFound)
	_, err = books.NewClient(server.URL, "key").SearchLibrary(t.Context(), "p", "x")
	require.ErrorIs(t, err, books.ErrNotFound)
	_, err = books.NewClient(server.URL, "key").
		EnsureLibraryBook(t.Context(), "p", "x", "1", "s")
	require.ErrorIs(t, err, books.ErrExternalNotFound)
	server.Close()
	server = httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}),
	)
	defer server.Close()
	_, err = books.NewClient(server.URL, "key").
		GetLibraryBook(t.Context(), "p", uuid.New())
	require.ErrorIs(t, err, books.ErrRefused)
}
