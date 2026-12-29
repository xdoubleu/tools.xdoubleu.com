package http_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	bookshttp "tools.xdoubleu.com/apps/books/api/inbound/http"
	"tools.xdoubleu.com/apps/books/api/internal/epubtest"
	"tools.xdoubleu.com/platform/api/auth"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
)

func userAuth(id string) auth.Service { return sharedmocks.NewMockedAuthService(id) }

func TestAFileOfABook(t *testing.T) {
	c := newClient(t)
	book := c.file(epubtest.ChapterEPUB(title("On file"), "Someone"))
	assert.Equal(t, []string{"epub"}, book.Formats)
	assert.Contains(t, book.Tags, "own-digital")

	file := read[bookshttp.File](c, path(book)+"/file?format=epub")
	assert.Equal(t, "epub", file.Format)
	assert.NotEmpty(t, file.URL)
	assert.Equal(t, unknown, c.status(get, path(book)+"/file?format=pdf", nil))
	assert.Equal(t, refused, c.status(get, path(book)+"/file?format=doc", nil))

	kepub := read[bookshttp.Kepub](c, path(book)+"/kepub")
	assert.Equal(t, bookshttp.Kepub{HasEPUB: true, HasPDF: false, Status: ""}, kepub)
	assert.Equal(t, accepted, c.status(post, path(book)+"/kepub", nil))

	c.does(put, path(book)+"/kobo-sync", nil)
	assert.Contains(t, c.find(book.Book.Title).Tags, "kobo-sync")
	c.does(del, path(book)+"/kobo-sync", nil)
	assert.NotContains(t, c.find(book.Book.Title).Tags, "kobo-sync")
}

func TestUploadsThatCannotBe(t *testing.T) {
	c := newClient(t)
	assert.Equal(t, 413, c.status(post, "/uploads", body{
		"filename": "a.pdf", "contentType": "application/pdf", "size": 1 << 40,
	}))
	for id, status := range map[string]int{"users/somebody/uploads/a.epub": 403} {
		assert.Equal(t, status, c.status(post, "/uploads/finished", body{
			"id": id, "filename": "a.epub", "contentType": "application/epub+zip",
		}))
	}
}

func TestHowFarSomeoneIs(t *testing.T) {
	c := newClient(t)
	book := c.file(epubtest.PhysicalEPUB(title("Far"), false))
	c.does(put, path(book)+"/tags/own-physical", nil)
	at := path(book) + "/reading"
	assert.Nil(t, read[bookshttp.Read](c, at).Reading)

	chapters := read[bookshttp.Copy](c, path(book)+"/copy").Chapters
	require.NotEmpty(t, chapters)
	c.does(put, at, body{
		"source": "web", "percent": 12, "location": "here",
		"position": body{"href": chapters[0].Position.Href, "offset": 3},
		"readAt":   "2026-03-04T05:06:07Z",
	})
	reading := read[bookshttp.Read](c, at).Reading
	require.NotNil(t, reading)
	assert.Equal(t, 12, reading.Percent)
	assert.Equal(t, "here", reading.Location)
	assert.Equal(t, chapters[0].Position.Href, reading.Position.Href)

	for _, position := range []body{{}, {"page": 1, "href": "a"}, {"offset": 2}} {
		assert.Equal(t, refused, c.status(put, at,
			body{"source": "web", "percent": 1, "position": position}))
	}
	assert.Equal(t, refused,
		c.status(put, at, body{"source": "tablet", "percent": 1}))
	c.does(put, at, body{"source": "manual", "percent": 20})
}

func TestThePrintedCopy(t *testing.T) {
	c := newClient(t)
	book := c.file(epubtest.PhysicalEPUB(title("Printed"), false))
	at := path(book) + "/copy"
	c.does(put, path(book)+"/tags/own-physical", nil)

	before := read[bookshttp.Copy](c, at)
	assert.True(t, before.Syncable)
	first := before.Chapters[0].Position
	c.does(put, at, body{"pageCount": 200, "textStartPage": 5, "anchors": []body{
		{"page": 9, "href": first.Href, "offset": first.Offset},
	}})
	after := read[bookshttp.Copy](c, at)
	assert.Equal(t, 200, after.PageCount)
	assert.Equal(t, 5, after.TextStartPage)
	assert.Equal(t, 9, after.Anchors[0].Page)
	assert.Equal(t, 200, c.find(book.Book.Title).PhysicalPageCount)

	assert.Equal(t, refused, c.status(put, at,
		body{"anchors": []body{{"page": 0, "href": "a"}}}))
}

func TestAnArticle(t *testing.T) {
	c := newClient(t)
	book := c.add(title("Article"), nil)
	_, err := testDB.Exec(t.Context(),
		"UPDATE books.books SET content_html = '<p>Text</p>' WHERE id = $1",
		book.Book.ID)
	require.NoError(t, err)
	assert.Equal(t, "<p>Text</p>",
		read[bookshttp.Content](c, path(book)+"/content").HTML)
	assert.True(t, c.find(book.Book.Title).Book.HasContent)
}

// The pages show covers and the insides of books from these addresses.
func TestTheInsidesOfABook(t *testing.T) {
	c := newClient(t)
	book := c.file(epubtest.ChapterEPUB(title("Inside"), "Someone"))
	at := "/api/book/" + book.Book.ID + "/webpub/manifest.json"
	status, manifest := c.send(get, at, nil)
	assert.Equal(t, ok, status)
	assert.True(t, strings.Contains(manifest, "readingOrder"))
	assert.Equal(t, unknown, newClient(t).status(get, at, nil))
	assert.Equal(t, unknown, c.status(get, "/api/cover/"+book.Book.ID, nil))
	assert.Equal(t, http.StatusForbidden,
		c.status(get, "/kobo/token/v1/initialization", nil), "not over https")
}
