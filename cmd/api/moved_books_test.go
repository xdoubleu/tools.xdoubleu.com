package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/consumption"
	"tools.xdoubleu.com/platform/api/gate"
)

// movedBooksOn is what the old server has of Books, with Books' own database, and
// what it logs.
func movedBooksOn(t *testing.T) (movedBooks, *pgxpool.Pool, *bytes.Buffer) {
	t.Helper()
	_, name := serviceDBNames(t)
	_, err := testApp.db.Exec(t.Context(), "CREATE DATABASE "+name)
	require.NoError(t, err)
	own := serviceDBPool(t, "", name)
	cfg := testApp.config
	cfg.BooksDBDsn = serviceDBURL(t, "", name)
	require.NoError(t, standalone(t, "books").ApplyMigrations(t.Context(), own))
	var logs bytes.Buffer
	moved := newMovedBooks(t.Context(), testApp.auth,
		slog.New(slog.NewTextHandler(&logs, nil)), cfg, testApp.db)
	t.Cleanup(func() { _ = moved.Shutdown(t.Context()) })
	return moved, own, &logs
}

func TestMovedBooksReadsTheOwnDatabase(t *testing.T) {
	moved, own, _ := movedBooksOn(t)
	userID, subject := linkedPerson(t)
	unlinked := subjectOf(t, freshTestUser(t))
	reading, wanted := uuid.New(), uuid.New()
	exec1(t, own, `
		INSERT INTO books.books (id, title, authors)
		VALUES ('`+reading.String()+`', 'Busy', '{A}'),
			('`+wanted.String()+`', 'Later', '{B}')`)
	exec1(t, own, `
		INSERT INTO books.user_books (user_id, book_id, status)
		VALUES ('`+subject+`', '`+reading.String()+`', 'currently-reading'),
			('`+subject+`', '`+wanted.String()+`', 'to-read')`)

	for person, count := range map[string]int{userID: 1, unlinked: 0} {
		current, err := moved.ListCurrentlyReading(t.Context(), person, 5)
		require.NoError(t, err)
		assert.Len(t, current, count)
		read, err := moved.ListConsumption(t.Context(), person)
		require.NoError(t, err)
		assert.Len(t, read, count)
		backlog, err := moved.ListBacklog(t.Context(), person)
		require.NoError(t, err)
		assert.Len(t, backlog, count)
	}
	got, err := moved.GetLibraryBookByID(t.Context(), userID, reading)
	require.NoError(t, err)
	assert.Equal(t, "Busy", got.Title)

	_, err = moved.GetLibraryBookByID(t.Context(), unlinked, reading)
	require.ErrorIs(t, err, errNotLinked)
	_, err = moved.EnsureLibraryBook(t.Context(), unlinked, "unicat", "1", "read")
	require.ErrorIs(t, err, errNotLinked)
	require.ErrorIs(t,
		moved.WantBook(t.Context(), unlinked, "unicat:1"), errNotLinked)
	require.ErrorIs(t, moved.MarkBookSeen(t.Context(), unlinked, "unicat:1",
		consumption.Seen{}), errNotLinked) //nolint:exhaustruct // never read
}

func TestMovedBooksFailsWithoutAnAnswer(t *testing.T) {
	moved, _, _ := movedBooksOn(t)
	broken, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := moved.ListCurrentlyReading(broken, testUserID, 5)
	require.Error(t, err)
	_, err = moved.ListConsumption(broken, testUserID)
	require.Error(t, err)
	_, err = moved.ListBacklog(broken, testUserID)
	require.Error(t, err)
	_, err = moved.FindBook(broken, testUserID, "Dune", "")
	require.Error(t, err)
	_, err = moved.GetLibraryBookByID(broken, testUserID, uuid.New())
	require.Error(t, err)
	_, err = moved.EnsureLibraryBook(broken, testUserID, "none", "1", "read")
	require.Error(t, err)
	require.Error(t, moved.WantBook(broken, testUserID, "none:1"))
	require.Error(t, moved.MarkBookSeen(broken, testUserID, "none:1",
		consumption.Seen{})) //nolint:exhaustruct // never read

	// Someone who is linked gets as far as the catalogues.
	userID, _ := linkedPerson(t)
	_, err = moved.EnsureLibraryBook(t.Context(), userID, "none", "1", "read")
	require.Error(t, err)
	require.Error(t, moved.WantBook(t.Context(), userID, "none:1"))
	require.Error(t, moved.MarkBookSeen(t.Context(), userID, "none:1",
		consumption.Seen{})) //nolint:exhaustruct // never read
}

// A Kobo keeps the address it once got, so what it asks here reaches Books as it was
// sent, and it hears what Books said.
func TestMovedBooksPassesKobosOn(t *testing.T) {
	moved, _, logs := movedBooksOn(t)
	assert.Equal(t, "https://books.xdoubleu.com", moved.address)
	const secret = "s3cret"
	booksApp := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			assert.Equal(t, "state", string(body))
			assert.Equal(t, "PUT /books/kobo/"+secret+"/v1/library/1/state?a=b",
				r.Method+" "+r.URL.RequestURI())
			assert.Equal(t, "x", r.Header.Get("X-Kobo-Synctoken"))
			assert.Empty(t, r.Header.Get("Cookie"))
			w.Header().Set("Location", "https://files.example/1")
			w.WriteHeader(http.StatusFound)
		}))
	defer booksApp.Close()

	send := func(to string) *httptest.ResponseRecorder {
		moved.address = to
		mux := http.NewServeMux()
		moved.Routes("books",
			gate.New(mux, moved.books.Logger, nil, access.Of("books")))
		r := httptest.NewRequest(http.MethodPut,
			"/books/kobo/"+secret+"/v1/library/1/state?a=b",
			strings.NewReader("state"))
		r.Header.Set("X-Kobo-Synctoken", "x")
		r.Header.Set("Cookie", "of=someone")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	answer := send(booksApp.URL)
	assert.Equal(t, http.StatusFound, answer.Code)
	assert.Equal(t, "https://files.example/1", answer.Header().Get("Location"))
	assert.Equal(t, http.StatusBadGateway, send("http://127.0.0.1:1").Code)
	assert.Contains(t, logs.String(), "Books doesn't answer a Kobo")
	assert.NotContains(t, logs.String(), secret)
	assert.Panics(t, func() { send(":") })
}
