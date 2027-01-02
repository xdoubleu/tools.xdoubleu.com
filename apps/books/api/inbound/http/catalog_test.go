package http_test

import (
	"math/rand/v2"
	"net/http"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	bookshttp "tools.xdoubleu.com/apps/books/api/inbound/http"
)

// isbn is one that no other test has.
func isbn() string {
	const digits = 10_000_000_000
	return "978" + strconv.Itoa(digits + rand.IntN(digits))[1:]
}

func TestTheCatalogueIsForAdmins(t *testing.T) {
	c := newClient(t)
	id := uuid.NewString()
	for _, r := range []struct{ method, path string }{
		{get, "/catalog/books?sources=unicat"},
		{put, "/catalog/books/" + id},
		{get, "/catalog/books/" + id + "/sources"},
		{post, "/catalog/books/" + id + "/sources"},
		{post, "/catalog/books/" + id + "/choice"},
		{get, "/catalog/duplicates"},
		{post, "/catalog/merges"},
		{get, "/catalog/proposals"},
		{get, "/catalog/scan"},
		{post, "/catalog/scan"},
		{del, "/catalog/scan"},
		{get, "/catalog/stats"},
		{post, "/storage/scan"},
	} {
		assert.Equal(
			t,
			http.StatusForbidden,
			c.status(r.method, r.path, body{}),
			r.path,
		)
	}
}

func TestCorrectingABook(t *testing.T) {
	c := newAdmin(t)
	taken := isbn()
	c.add(title("Has it"), body{"isbn13": taken})
	name := title("Wrong")
	book := c.add(name, nil)
	at := "/catalog/books/" + book.Book.ID

	right := title("Right")
	number := isbn()
	c.does(put, at, body{
		"title":       right,
		"authors":     []string{"A", "B"},
		"isbn13":      number,
		"description": "New.",
		"pageCount":   321,
		"coverUrl":    "https://example.com/n.jpg",
		"series":      body{"name": "S", "position": 1, "positionEnd": 3},
	})
	got := c.find(right).Book
	assert.Equal(t, []string{"A", "B"}, got.Authors)
	assert.Equal(t, number, got.ISBN13)
	assert.Equal(t, 321, got.PageCount)
	assert.InDelta(t, 3, *got.Series.PositionEnd, 0)

	status, raw := c.send(put, at,
		body{"title": right, "authors": []string{}, "isbn13": taken})
	assert.Equal(t, conflict, status)
	assert.Contains(t, raw, "already assigned")
	assert.Equal(t, refused, c.status(put, at,
		body{"title": right, "authors": []string{}, "isbn13": "12"}))
	assert.Equal(t, unknown, c.status(put, "/catalog/books/none",
		body{"title": right, "authors": []string{}}))
}

func TestTheSameBookTwice(t *testing.T) {
	c := newAdmin(t)
	name := title("Twice")
	c.add(name, body{"isbn13": isbn()})
	c.add(name, body{"isbn13": isbn(), "status": "read"})
	_, err := testDB.Exec(t.Context(), `UPDATE books.books SET
		cover_url = 'https://example.com/' || id WHERE title = $1`, name)
	require.NoError(t, err)

	groups := read[[]bookshttp.Duplicate](c, "/catalog/duplicates")
	require.Len(t, groups, 1)
	require.Len(t, groups[0].Books, 2)
	winner, loser := groups[0].Books[0].Book, groups[0].Books[1].Book
	assert.Equal(t, unknown, c.status(post, "/catalog/merges", body{
		"winner": winner.ID, "losers": []string{loser.ID},
		"coverFrom": uuid.NewString(),
	}))
	merged := title("Once")
	want[bookshttp.Merged](c, ok, post, "/catalog/merges", body{
		"winner": winner.ID, "losers": []string{loser.ID},
		"metadata":  body{"title": merged, "authors": []string{"Both"}},
		"coverFrom": loser.ID, "status": "currently-reading",
	})
	assert.Equal(t, "currently-reading", c.find(merged).Status)
	version := func(cover string) string { return cover[len(cover)-8:] }
	assert.Equal(t, version(loser.Cover), version(c.find(merged).Book.Cover))
	assert.Empty(t, read[[]bookshttp.Duplicate](c, "/catalog/duplicates"))
	assert.Equal(t, refused, c.status(post, "/catalog/merges",
		body{"winner": winner.ID, "losers": []string{}}))
}

func TestWhatOtherSitesSay(t *testing.T) {
	c := newAdmin(t)
	book := c.add(title("Odyssey"), nil)
	at := "/catalog/books/" + book.Book.ID + "/sources"

	proposal := read[bookshttp.Proposal](c, at+"?title=The+Odyssey&author=Homer")
	assert.Equal(t, book.Book.ID, proposal.Book)
	require.NotEmpty(t, proposal.Sources)
	found := proposal.Sources[0]
	assert.Equal(t, "The Odyssey", found.Title)
	assert.Contains(t, found.Differs, "title")

	// Takes the ISBN away from any book that a run before this one gave it to.
	_, err := testDB.Exec(t.Context(),
		"UPDATE books.books SET isbn13 = NULL WHERE isbn13 = $1", found.ISBN13)
	require.NoError(t, err)
	c.does(post, at, body{"source": found.Source, "index": found.Index,
		"title": "The Odyssey", "author": "Homer"})
	assert.Equal(t, 300, c.find("The Odyssey").Book.PageCount)
	assert.Equal(t, unknown, c.status(post, "/catalog/books/none/choice",
		body{"source": "hardcover"}))
}

func TestTheScan(t *testing.T) {
	c := newAdmin(t)
	c.add(title("Scanned"), nil)
	state := read[bookshttp.ScanState](c, "/catalog/scan")
	assert.False(t, state.Running)
	assert.Equal(t, accepted,
		c.status(post, "/catalog/scan", body{"everything": true}))
	c.does(del, "/catalog/scan", nil)
	assert.Equal(t, accepted, c.status(post, "/storage/scan", nil))

	stats := read[bookshttp.Stats](c, "/catalog/stats")
	assert.Positive(t, stats.Books)
	assert.Len(t, stats.Sources, 2)
	read[[]bookshttp.Proposal](c, "/catalog/proposals")
	read[[]bookshttp.CatalogBook](c, "/catalog/books?sources=hardcover")
	assert.Equal(t, refused, c.status(get, "/catalog/books?sources=nobody", nil))
}
