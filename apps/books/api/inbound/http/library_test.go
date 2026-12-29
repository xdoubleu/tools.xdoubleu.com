package http_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	bookshttp "tools.xdoubleu.com/apps/books/api/inbound/http"
)

func TestABookByHand(t *testing.T) {
	c := newClient(t)
	name := title("By hand")
	book := c.add(name, body{
		"coverUrl": "https://example.com/a.jpg", "description": "About it.",
		"series": body{"name": " Saga ", "position": 2, "total": 5},
	})

	assert.Equal(t, "to-read", book.Status)
	assert.Equal(t, []string{"Test Author"}, book.Book.Authors)
	assert.Equal(t, "About it.", book.Book.Description)
	assert.Empty(t, book.Tags)
	assert.Regexp(t,
		`^/books/api/cover/`+book.Book.ID+`\?v=[0-9a-f]{8}$`, book.Book.Cover)
	require.NotNil(t, book.Book.Series)
	assert.Equal(t, "Saga", book.Book.Series.Name)
	assert.InDelta(t, 2, *book.Book.Series.Position, 0)

	assert.Equal(t, refused,
		c.status(post, "/library", body{"provider": "manual", "title": ""}))
	assert.Equal(t, "saved for later",
		c.add(title("Shelved"), body{"status": "saved for later"}).Status)
}

func TestReadingABook(t *testing.T) {
	c := newClient(t)
	name := title("Read twice")
	book := c.add(name, nil)

	c.does(put, path(book)+"/status", body{"status": "currently-reading",
		"favourite": false})
	c.does(put, path(book)+"/progress", body{"mode": "pages", "page": 42})
	book = c.find(name)
	assert.Equal(t, "pages", book.ProgressMode)
	assert.Equal(t, 42, book.CurrentPage)

	c.does(put, path(book)+"/status",
		body{"status": "read", "favourite": true, "rating": 4})
	book = c.find(name)
	assert.Equal(t, 4, book.Rating)
	assert.Contains(t, book.Tags, "favourite")
	assert.Len(t, book.FinishedAt, 1)

	c.does(put, path(book)+"/finished",
		body{"days": []string{"2019-05-01", "2021-06-02"}})
	assert.Equal(t, []time.Time{
		time.Date(2019, 5, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2021, 6, 2, 0, 0, 0, 0, time.UTC),
	}, utc(c.find(name).FinishedAt))
	assert.Equal(t, refused,
		c.status(put, path(book)+"/finished", body{"days": []string{"yesterday"}}))
	assert.Equal(t, refused, c.status(put, path(book)+"/status",
		body{"status": "read", "favourite": true, "rating": 6}))

	finishes := read[bookshttp.Finishes](c, "/progress?from=2019-01-01&to=2021-12-31")
	assert.Equal(t, "2019-01-01", finishes.From)
	require.NotEmpty(t, finishes.Days)
	assert.Equal(t, "2", finishes.Days[len(finishes.Days)-1].Total)

	c.does(del, path(book), nil)
	assert.Empty(t, c.library().Finished)
}

func utc(times []time.Time) []time.Time {
	out := make([]time.Time, 0, len(times))
	for _, at := range times {
		out = append(out, at.UTC())
	}
	return out
}

func TestSomeoneElsesBookStaysTheirs(t *testing.T) {
	owner, other := newClient(t), newClient(t)
	book := owner.add(title("Mine"), nil)

	assert.Empty(t, other.library().Wishlist)
	for _, change := range []struct {
		method, path string
		in           any
	}{
		{put, "/progress", body{"mode": "percent", "percent": 5}},
		{put, "/finished", body{"days": []string{"2020-01-01"}}},
		{put, "/tags/mine", nil},
		{get, "/content", nil},
		{get, "/file", nil},
		{put, "/kobo-sync", nil},
	} {
		assert.NotEqual(t, ok, other.status(change.method,
			path(book)+change.path, change.in), change.path)
	}
	assert.Equal(t, book, owner.find(book.Book.Title))
	assert.Equal(t, unknown, owner.status(get, "/library/none/content", nil))
}

func TestSearch(t *testing.T) {
	c := newClient(t)
	name := title("Findable")
	c.add(name, nil)

	assert.Empty(t, read[bookshttp.Found](c, "/search?q=+").Books)
	found := read[bookshttp.Found](c, "/search?q=Findable")
	require.Len(t, found.Books, 1)
	assert.Equal(t, name, found.Books[0].Book.Title)
	assert.False(t, found.More)
	assert.Empty(t, read[bookshttp.Found](c, "/search?q=Findable&page=2").Books)

	assert.Empty(t, read[[]bookshttp.ExternalBook](c, "/external?q="))
	external := read[[]bookshttp.ExternalBook](c, "/external?q=odyssey")
	require.Len(t, external, 1)
	assert.Equal(t, "The Odyssey", external[0].Title)
	assert.Equal(t, external[0],
		read[bookshttp.ExternalBook](c, "/external/hardcover/"+external[0].ISBN13))
	assert.Equal(t, unknown, c.status(get, "/external/elsewhere/1", nil))
}

func TestImport(t *testing.T) {
	c := newClient(t)
	name := title("Imported")
	csv := "Book Id,Title,Author,ISBN,ISBN13,My Rating,Exclusive Shelf," +
		"Bookshelves with positions,Date Read\n" +
		`1,` + name + `,Someone,"=""""","=""""",4,read,"read (#1)",2023/05/20` + "\n"

	assert.Equal(t, 1,
		want[bookshttp.Imported](c, ok, post, "/import", body{"csv": csv}).Books)
	assert.Equal(t, 4, c.find(name).Rating)
	assert.Equal(t, refused, c.status(post, "/import", body{"csv": ""}))
}

func TestShelvesAndTags(t *testing.T) {
	c := newClient(t)
	name := title("Tagged")
	book := c.add(name, nil)

	c.does(post, "/shelves", body{"name": "beach"})
	assert.Equal(t, refused, c.status(post, "/shelves", body{"name": "read"}))
	c.does(put, path(book)+"/status", body{"status": "beach", "favourite": false})
	assert.EqualValues(t, 1, want[bookshttp.Changed](
		c, ok, put, "/shelves/beach", body{"name": "by the sea/lake"}).Books)
	assert.Equal(t, "by the sea/lake", c.find(name).Status)
	assert.EqualValues(t, 1, want[bookshttp.Changed](
		c, ok, del, "/shelves/by%20the%20sea%2Flake?target=to-read", nil).Books)
	assert.Equal(t, "to-read", c.find(name).Status)

	c.does(put, path(book)+"/tags/gift", nil)
	c.does(put, path(book)+"/tags/gift", nil)
	assert.Equal(t, []string{"gift"}, c.find(name).Tags)
	assert.EqualValues(t, 1, want[bookshttp.Changed](
		c, ok, put, "/tags/gift", body{"name": "present"}).Books)
	assert.EqualValues(t, 1,
		want[bookshttp.Changed](c, ok, del, "/tags/present", nil).Books)
	assert.Empty(t, c.find(name).Tags)

	c.does(put, path(book)+"/tags/gift", nil)
	c.does(del, path(book)+"/tags/gift", nil)
	assert.Empty(t, c.find(name).Tags)
	assert.Equal(t, refused, c.status(put, path(book)+"/tags/own-bol", nil))
}

func TestSeries(t *testing.T) {
	c := newClient(t)
	name := title("Trilogy")
	c.add(title("Volume two"), body{"status": "read",
		"series": body{"name": name, "position": 2}})
	at := "/series/" + name[:7] + "%20" + name[8:]

	whole := read[bookshttp.WholeSeries](c, at)
	require.Len(t, whole.Volumes, 2)
	assert.Equal(t, "The Odyssey", whole.Volumes[0].External.Title)
	assert.NotNil(t, whole.Volumes[1].Book)

	state := func() string {
		for _, one := range read[[]bookshttp.SeriesSummary](c, "/series") {
			if one.Name == name {
				return one.State
			}
		}
		return ""
	}
	c.does(put, at, nil)
	assert.Equal(t, "in-progress", state())
	c.does(put, at+"/drop", nil)
	assert.Equal(t, "dropped", state())
	c.does(del, at+"/drop", nil)
	c.does(put, at+"/not-a-series", nil)
	assert.Equal(t, "not-a-series", state())
	assert.True(t, read[bookshttp.WholeSeries](c, at).NotASeries)
	c.does(del, at+"/not-a-series", nil)
	assert.Equal(t, "in-progress", state())
	assert.Equal(t, refused, c.status(put, "/series/%20", nil))
}

func TestKobosAreTheirOwners(t *testing.T) {
	c := newClient(t)
	assert.Empty(t, read[[]bookshttp.Device](c, "/kobo/devices"))

	id := uuid.NewString()
	owner := uuid.NewString()
	_, err := testDB.Exec(t.Context(), `INSERT INTO books.kobo_devices
		(id, user_id, name, serial, device_id) VALUES ($1, $2, 'Libra', '', $3)`,
		id, owner, "dev-"+id)
	require.NoError(t, err)
	assert.NotEqual(t, http.StatusOK, c.status(del, "/kobo/devices/"+id, nil))

	mine := as(t, userAuth(owner))
	devices := read[[]bookshttp.Device](mine, "/kobo/devices")
	require.Len(t, devices, 1)
	assert.Equal(t, "Libra", devices[0].Name)
	mine.does(del, "/kobo/devices/"+id, nil)
	assert.Empty(t, read[[]bookshttp.Device](mine, "/kobo/devices"))
}
