//nolint:exhaustruct // sparse fixtures
package http_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	lphttp "tools.xdoubleu.com/apps/learningpaths/api/inbound/http"
)

func question(prompt string, correct int) body {
	return body{
		"prompt": prompt, "options": []string{"a", "b"},
		"correctAnswerIndex": correct,
	}
}

func quizPath() body {
	stage := module("Basics", item("read", "Read it"), item("checkpoint", "Test"))
	stage["quiz"] = []body{question("First?", 1), question("Second?", 0)}
	p := path("Go", stage)
	p["goal"], p["routine"] = "Write Go", "daily"
	p["reminderSchedules"] = map[string]string{"Read": "every day"}
	p["resources"] = []body{{"text": "The tour"}}
	return p
}

func TestAPathIsMadeChangedPausedAndRemoved(t *testing.T) {
	c := serve(t, newUser(), elsewhere{})
	id := c.add(quizPath())

	got := c.read(id)
	assert.Equal(t, "Write Go", got.Goal)
	assert.Equal(t, map[string]string{"read": "every day"}, got.ReminderSchedules)
	assert.Equal(t, "The tour", got.Resources[0].Text)
	require.Len(t, got.Modules[0].Items, 2)
	require.Len(t, got.Modules[0].Quiz, 2)

	list := want[lphttp.PathList](c, ok, get, "/paths?limit=1", nil)
	assert.False(t, list.HasMore)
	assert.Equal(t, int32(2), list.Paths[0].ItemCount)

	first := got.Modules[0].Items[0].ID
	require.Equal(t, gone,
		c.status(put, "/items/"+first+"/completed", body{"completed": true}))
	changed := quizPath()
	changed["title"] = "Go again"
	require.Equal(t, gone, c.status(put, "/paths/"+id, changed))
	got = c.read(id)
	assert.Equal(t, "Go again", got.Title)
	assert.Equal(t, int32(1), got.CompletedCount, "progress stays")

	require.Equal(t, gone,
		c.status(put, "/paths/"+id+"/paused", body{"paused": true}))
	assert.True(t, c.read(id).Paused)

	require.Equal(t, gone, c.status(del, "/paths/"+id, nil))
	assert.Equal(t, unknown, c.status(get, "/paths/"+id, nil))
}

func TestPassingAQuizCompletesItsCheckpoint(t *testing.T) {
	c := serve(t, newUser(), elsewhere{})
	id := c.add(quizPath())
	stage := c.read(id).Modules[0].ID
	answerTo := "/paths/" + id + "/modules/" + stage + "/quiz"

	half := want[lphttp.QuizResult](
		c, ok, post, answerTo, body{"answers": []int{1, -1}})
	assert.Equal(t, lphttp.QuizResult{
		Correct: []bool{true, false}, Percent: 50, Passed: false,
	}, half)
	assert.False(t, c.read(id).Modules[0].QuizPassed)

	for range 2 {
		all := want[lphttp.QuizResult](
			c, ok, post, answerTo, body{"answers": []int{1, 0}})
		assert.True(t, all.Passed)
	}
	got := c.read(id).Modules[0]
	assert.True(t, got.QuizPassed)
	assert.True(t, got.Items[1].Completed)
	assert.False(t, got.Items[0].Completed)

	missing := "/paths/" + id + "/modules/" + uuid.NewString() + "/quiz"
	assert.Equal(t, unknown, c.status(post, missing, body{"answers": []int{}}))
}

func TestNobodyReachesAnotherPersonsPaths(t *testing.T) {
	owner := serve(t, newUser(), elsewhere{})
	other := serve(t, newUser(), elsewhere{})
	id := owner.add(quizPath())
	got := owner.read(id)
	stage, step := got.Modules[0].ID, got.Modules[0].Items[0].ID

	for _, request := range []struct {
		method, path string
		in           any
	}{
		{get, "/paths/" + id, nil},
		{put, "/paths/" + id, path("Mine now")},
		{del, "/paths/" + id, nil},
		{put, "/paths/" + id + "/paused", body{"paused": true}},
		{put, "/items/" + step + "/completed", body{"completed": true}},
		{
			post, "/paths/" + id + "/modules/" + stage + "/quiz",
			body{"answers": []int{1, 0}},
		},
	} {
		status := other.status(request.method, request.path, request.in)
		assert.Equal(t, unknown, status, request.method+" "+request.path)
	}

	assert.Empty(t, want[lphttp.PathList](other, ok, get, "/paths", nil).Paths)
	assert.Equal(t, got, owner.read(id))
}

func TestWhatIsNotThereOrNotRight(t *testing.T) {
	c := serve(t, newUser(), elsewhere{})
	for _, request := range []string{"/paths/nonsense", "/paths/" + uuid.NewString()} {
		assert.Equal(t, unknown, c.status(get, request, nil), request)
		assert.Equal(t, unknown, c.status(del, request, nil), request)
	}
	assert.Equal(t, refused, c.status(post, "/paths", path("")))

	linked := path("Go")
	linked["resources"] = []body{{"text": "", "linkedBookId": uuid.NewString()}}
	assert.Equal(t, refused, c.status(post, "/paths", linked))
	id := c.add(path("Go"))
	assert.Equal(t, refused, c.status(put, "/paths/"+id, linked))
	linked["resources"] = []body{{"text": "", "linkedFeedItemId": uuid.NewString()}}
	assert.Equal(t, refused, c.status(post, "/paths", linked))
}

func TestLinkingToBooksAndFeeds(t *testing.T) {
	c := serve(t, newUser(), elsewhere{books: &library{err: nil}, feeds: &stream{}})
	assert.Equal(t, lphttp.Links{Books: true, Feeds: true},
		want[lphttp.Links](c, ok, get, "/links", nil))
	assert.Equal(t, []lphttp.Choice{{ID: book.String(), Title: "go"}},
		want[[]lphttp.Choice](c, ok, get, "/books?query=go", nil))
	assert.Equal(t, []lphttp.Choice{{ID: feedItem.String(), Title: "The article"}},
		want[[]lphttp.Choice](c, ok, get, "/feed-items", nil))

	step := item("read", "Chapter one")
	step["linkedBookId"] = book
	p := path("Go", module("Basics", step))
	p["resources"] = []body{
		{"text": "", "linkedBookId": book},
		{"text": "", "linkedFeedItemId": feedItem},
	}
	got := c.read(c.add(p))

	assert.Equal(t, 40, got.Modules[0].Items[0].LinkedBook.ProgressPercent)
	assert.Equal(t, "The book", got.Resources[0].LinkedBook.Title)
	assert.Equal(t, "The article", got.Resources[1].LinkedFeedItem.Title)
	assert.Equal(t, refused, c.status(put,
		"/items/"+got.Modules[0].Items[0].ID+"/completed", body{"completed": true}))
}

func TestWithoutBooksAndFeedsWhatIsLinkedStays(t *testing.T) {
	user := newUser()
	with := serve(t, user, elsewhere{books: &library{err: nil}, feeds: &stream{}})
	step := item("read", "Chapter one")
	step["linkedBookId"] = book
	p := path("Go", module("Basics", step))
	p["resources"] = []body{
		{"text": "a", "linkedBookId": book},
		{"text": "b", "linkedFeedItemId": feedItem},
	}
	id := with.add(p)

	alone := serve(t, user, elsewhere{})
	assert.Equal(t, lphttp.Links{Books: false, Feeds: false},
		want[lphttp.Links](alone, ok, get, "/links", nil))
	for _, search := range []string{"/books", "/feed-items"} {
		assert.Equal(t, unavailable, alone.status(get, search, nil))
	}
	require.Equal(t, gone, alone.status(put, "/paths/"+id, p))
	got := alone.read(id)
	assert.Equal(t, book.String(), got.Modules[0].Items[0].LinkedBookID)
	assert.Nil(t, got.Modules[0].Items[0].LinkedBook)
	assert.Equal(t, feedItem.String(), got.Resources[1].LinkedFeedItemID)

	p["resources"] = []body{{"text": "", "linkedBookId": uuid.NewString()}}
	assert.Equal(t, refused, alone.status(put, "/paths/"+id, p))
	assert.Equal(t, refused, alone.status(post, "/paths", p))
}

func TestABrokenBooksIsNotShownToTheVisitor(t *testing.T) {
	user := newUser()
	books := &library{err: nil}
	c := serve(t, user, elsewhere{books: books})
	p := path("Go")
	p["resources"] = []body{{"text": "", "linkedBookId": book}}
	c.add(p)

	books.err = errors.New("down")
	assert.Equal(t, broken, c.status(get, "/books", nil))
}

func TestTodoist(t *testing.T) {
	alone := serve(t, newUser(), elsewhere{})
	assert.Equal(t, lphttp.Todoist{
		Available: false, Connected: false, NeedsReconnect: false, ConnectedAt: "",
	}, alone.todoist())
	assert.Equal(t, unavailable, alone.status(post, "/todoist/connection", nil))
	assert.Equal(t, unavailable, alone.status(del, "/todoist/connection", nil))

	at := time.Date(2029, 12, 27, 23, 30, 0, 0, time.UTC)
	todoist := &account{status: connectedSince(at), err: nil, synced: 0}
	c := serve(t, newUser(), elsewhere{todoist: todoist})
	assert.Equal(t, "2029-12-27T23:30:00Z", c.todoist().ConnectedAt)
	c.add(path("Go"))
	assert.Equal(t, 1, todoist.synced)
	assert.Equal(t, "https://todoist.test/ok",
		want[lphttp.Connect](c, ok, post, "/todoist/connection", nil).URL)
	assert.Equal(t, gone, c.status(del, "/todoist/connection", nil))
	assert.False(t, c.todoist().Connected)

	todoist.err = errors.New("down")
	assert.Equal(t, broken, c.status(get, "/todoist", nil))
	assert.Equal(t, broken, c.status(del, "/todoist/connection", nil))
}
