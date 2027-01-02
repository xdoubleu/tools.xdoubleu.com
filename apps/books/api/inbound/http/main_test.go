package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	books "tools.xdoubleu.com/apps/books/api"
	bookshttp "tools.xdoubleu.com/apps/books/api/inbound/http"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/hardcover/hardcovertest"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/objectstore"
	"tools.xdoubleu.com/common/api/auth"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/gate/gatetest"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/logging"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
	"tools.xdoubleu.com/common/api/testhelper"
)

const (
	ok       = http.StatusOK
	created  = http.StatusCreated
	accepted = http.StatusAccepted
	gone     = http.StatusNoContent
	refused  = http.StatusUnprocessableEntity
	unknown  = http.StatusNotFound
	conflict = http.StatusConflict

	get  = http.MethodGet
	post = http.MethodPost
	put  = http.MethodPut
	del  = http.MethodDelete
)

type body map[string]any

//nolint:gochecknoglobals // one setup for all tests
var (
	testCfg config.Config
	testDB  postgres.DB
	store   = objectstore.NewFake()
	web     = sharedmocks.NewMockWebFetchClient()
)

func appOf(who auth.Service) *books.Books {
	return books.NewInner(context.Background(), who, logging.NewNopLogger(),
		testCfg, testDB, books.Clients{
			Wikidata:         nil,
			UniCat:           nil,
			Hardcover:        hardcovertest.NewMockHardcoverClient(),
			ObjectStore:      store,
			WebFetch:         web,
			UpdateFeed:       updates,
			KoboStoreBaseURL: "", PublicAPIBaseURL: "",
		})
}

func TestMain(m *testing.M) {
	testCfg = testhelper.NewTestConfig()
	db := testhelper.ConnectTestDB(testCfg.DBDsn)
	testDB = db
	err := appOf(sharedmocks.NewMockedAuthService("")).
		ApplyMigrations(context.Background(), db)
	if err != nil {
		panic(err)
	}
	// Covers are fetched best-effort: that must fail at once.
	net.DefaultResolver = &net.Resolver{
		PreferGo: true, StrictErrors: false,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			return nil, errors.New("tests do not resolve names")
		},
	}
	os.Exit(m.Run())
}

// client sends requests as one user.
type client struct {
	t   *testing.T
	url string
}

func as(t *testing.T, who auth.Service) client {
	t.Helper()
	ts := httptest.NewServer(gatetest.BuildMux(books.Standalone{Books: appOf(who)}))
	t.Cleanup(ts.Close)
	return client{t: t, url: ts.URL + "/books"}
}

// newClient sends requests as someone with an empty library.
func newClient(t *testing.T) client {
	t.Helper()
	return as(t, sharedmocks.NewMockedAuthService(uuid.NewString()))
}

func newAdmin(t *testing.T) client {
	t.Helper()
	return as(t, sharedmocks.NewMockedAdminAuthService(uuid.NewString()))
}

// send returns the status and the raw answer.
func (c client) send(method, path string, in any) (int, string) {
	c.t.Helper()
	var sent io.Reader = http.NoBody
	if in != nil {
		raw, err := json.Marshal(in)
		require.NoError(c.t, err)
		sent = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(c.t.Context(), method, c.url+path, sent)
	require.NoError(c.t, err)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	require.NoError(c.t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	require.NoError(c.t, err)
	return res.StatusCode, string(raw)
}

type rawAnswer struct {
	status int
	header http.Header
	body   string
}

// sendRaw returns status, headers and body for a request that has no JSON body.
func (c client) getRaw(path string) rawAnswer {
	c.t.Helper()
	req, err := http.NewRequestWithContext(
		c.t.Context(), http.MethodGet, c.url+path, http.NoBody,
	)
	require.NoError(c.t, err)
	res, err := http.DefaultClient.Do(req)
	require.NoError(c.t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	require.NoError(c.t, err)
	return rawAnswer{status: res.StatusCode, header: res.Header, body: string(raw)}
}

func (c client) status(method, path string, in any) int {
	c.t.Helper()
	status, _ := c.send(method, path, in)
	return status
}

// does sends a change that has to succeed.
func (c client) does(method, path string, in any) {
	c.t.Helper()
	status, raw := c.send(method, path, in)
	require.Equal(c.t, gone, status, raw)
}

// want sends a request that has to succeed, and reads its answer.
func want[T any](c client, status int, method, path string, in any) T {
	c.t.Helper()
	got, raw := c.send(method, path, in)
	require.Equal(c.t, status, got, raw)
	var out T
	require.NoError(c.t, json.Unmarshal([]byte(raw), &out))
	return out
}

func read[T any](c client, path string) T {
	c.t.Helper()
	return want[T](c, ok, get, path, nil)
}

func (c client) library() bookshttp.Library {
	c.t.Helper()
	return read[bookshttp.Library](c, "/library")
}

// title makes a title no other test has: everyone shares one catalogue.
func title(name string) string { return name + " " + uuid.NewString() }

// add puts a book in the library, by hand, and returns it.
func (c client) add(name string, more body) bookshttp.Book {
	c.t.Helper()
	in := body{"provider": "manual", "title": name, "author": "Test Author"}
	for key, value := range more {
		in[key] = value
	}
	c.does(post, "/library", in)
	return c.find(name)
}

// find returns the book with this title.
func (c client) find(name string) bookshttp.Book {
	c.t.Helper()
	library := c.library()
	all := [][]bookshttp.Book{library.Reading, library.Wishlist, library.Finished}
	for _, shelf := range library.Shelves {
		all = append(all, shelf.Books)
	}
	for _, shelf := range all {
		for _, book := range shelf {
			if book.Book.Title == name {
				return book
			}
		}
	}
	require.Fail(c.t, "no such book", name)
	return bookshttp.Book{} //nolint:exhaustruct // not reached
}

// path is the address for changes to a book.
func path(book bookshttp.Book) string { return "/library/" + book.Book.ID }

// file gives the visitor a book with this EPUB, and returns it.
func (c client) file(epub []byte) bookshttp.Book {
	c.t.Helper()
	upload := want[bookshttp.Upload](c, created, post, "/uploads", body{
		"filename": "book.epub", "contentType": "application/epub+zip",
		"size": len(epub),
	})
	require.NoError(c.t, store.Put(c.t.Context(), upload.ID,
		bytes.NewReader(epub), int64(len(epub)), "application/epub+zip"))
	done := want[bookshttp.Uploaded](c, ok, post, "/uploads/finished", body{
		"id": upload.ID, "filename": "book.epub",
		"contentType": "application/epub+zip",
	})
	return c.find(done.Title)
}
