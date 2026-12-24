package books_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/internal/domain/consumption"
	iapp "tools.xdoubleu.com/internal/app"
)

func TestFindBook(t *testing.T) {
	ctx := context.Background()
	const uid = "books-find-test-user"
	_, err := testDB.Exec(ctx, "DELETE FROM books.user_books WHERE user_id = $1", uid)
	require.NoError(t, err)

	m, err := testApp.FindBook(ctx, uid, "Odyssey", "Homer")
	require.NoError(t, err)
	require.NotNil(t, m)
	assert.Equal(t, "The Odyssey", m.Title)
	assert.Equal(t, "Homer", m.Creator)
	assert.Equal(t, "hardcover:9780140447934", m.Ref)
	assert.Equal(t, "https://hardcover.app/cover.jpg", m.ImageURL)
	assert.False(t, m.Known)
	require.NotNil(t, m.Audience)
	assert.Equal(t, 2500, *m.Audience)

	_, err = testApp.EnsureLibraryBook(
		ctx,
		uid,
		"hardcover",
		"9780140447934",
		"to-read",
	)
	require.NoError(t, err)
	m, err = testApp.FindBook(ctx, uid, "The Odyssey", "")
	require.NoError(t, err)
	require.NotNil(t, m)
	assert.True(t, m.Known)

	m, err = testApp.FindBook(ctx, uid, "Some Other Book", "Homer")
	require.NoError(t, err)
	assert.Nil(t, m)
}

func TestFindBook_LibraryError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := testApp.FindBook(ctx, "books-find-test-user", "Odyssey", "Homer")
	assert.Error(t, err)
}

func TestWantBook(t *testing.T) {
	ctx := context.Background()
	const uid = "books-want-test-user"
	_, err := testDB.Exec(ctx, "DELETE FROM books.user_books WHERE user_id = $1", uid)
	require.NoError(t, err)

	require.NoError(t, testApp.WantBook(ctx, uid, "hardcover:9780140447934"))
	m, err := testApp.FindBook(ctx, uid, "The Odyssey", "")
	require.NoError(t, err)
	require.NotNil(t, m)
	assert.True(t, m.Known)
	var status string
	require.NoError(t, testDB.QueryRow(ctx,
		"SELECT status FROM books.user_books WHERE user_id = $1", uid).Scan(&status))
	assert.Equal(t, "to-read", status)

	var httpErr *iapp.HTTPError
	require.ErrorAs(t, testApp.WantBook(ctx, uid, "nowhere"), &httpErr)
	assert.Equal(t, http.StatusNotFound, httpErr.Status)
}

func TestMarkBookSeen(t *testing.T) {
	ctx := context.Background()
	const uid = "books-seen-test-user"
	_, err := testDB.Exec(ctx, "DELETE FROM books.user_books WHERE user_id = $1", uid)
	require.NoError(t, err)

	seen := consumption.Seen{Rating: 4, UnknownDate: false}
	require.NoError(t, testApp.MarkBookSeen(ctx, uid, "hardcover:9780140447934", seen))
	var status string
	var rating *int
	require.NoError(t, testDB.QueryRow(ctx,
		"SELECT status, rating FROM books.user_books WHERE user_id = $1", uid,
	).Scan(&status, &rating))
	assert.Equal(t, "read", status)
	require.NotNil(t, rating)
	assert.Equal(t, 4, *rating)

	var httpErr *iapp.HTTPError
	require.ErrorAs(t, testApp.MarkBookSeen(ctx, uid, "nowhere", seen), &httpErr)
	assert.Equal(t, http.StatusNotFound, httpErr.Status)

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	assert.Error(
		t,
		testApp.MarkBookSeen(cancelled, uid, "hardcover:9780140447934", seen),
	)
}
