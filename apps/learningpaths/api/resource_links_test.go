package learningpaths_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	lphttp "tools.xdoubleu.com/apps/learningpaths/api/inbound/http"
)

// seedLibraryBook stages a books library entry owned by owner via SQL.
func seedLibraryBook(t *testing.T, owner, title string) uuid.UUID {
	t.Helper()
	ctx := context.Background()

	var bookID uuid.UUID
	err := testDB.QueryRow(ctx, `
		INSERT INTO books.books (title) VALUES ($1) RETURNING id
	`, title).Scan(&bookID)
	require.NoError(t, err)

	_, err = testDB.Exec(ctx, `
		INSERT INTO books.user_books (user_id, book_id, status)
		VALUES ($1, $2, 'to_read')
	`, owner, bookID)
	require.NoError(t, err)

	return bookID
}

// seedFeedItem stages a feeds item owned by owner directly via SQL.
func seedFeedItem(t *testing.T, owner, title string) uuid.UUID {
	t.Helper()
	ctx := context.Background()

	var feedID uuid.UUID
	err := testDB.QueryRow(ctx, `
		INSERT INTO feeds.feeds (id, user_id, url, title, source_type)
		VALUES (gen_random_uuid(), $1, $2, $3, 'rss')
		RETURNING id
	`, owner, "https://example.com/"+title+"/"+uuid.NewString(), title+" Feed").
		Scan(&feedID)
	require.NoError(t, err)

	var itemID uuid.UUID
	err = testDB.QueryRow(ctx, `
		INSERT INTO feeds.items (feed_id, guid, title, source_url, published_at)
		VALUES ($1, $2, $3, $4, now())
		RETURNING id
	`, feedID, title+"-guid", title, "https://example.com/"+title+"/article").
		Scan(&itemID)
	require.NoError(t, err)

	return itemID
}

func TestCreateLearningPath_LinkedBookResolved(t *testing.T) {
	bookID := seedLibraryBook(t, userID, "Linked Book")
	body := pathBody("Path With Linked Book")
	body["resources"] = []any{map[string]any{
		"text": "", "linkedBookId": bookID.String(),
	}}
	created := wantJSON[lphttp.Created](t, http.StatusCreated,
		http.MethodPost, "/paths", body)
	resp := wantJSON[lphttp.Path](t, http.StatusOK,
		http.MethodGet, "/paths/"+created.ID, nil)
	require.Len(t, resp.Resources, 1)
	res := resp.Resources[0]
	assert.Equal(t, bookID.String(), res.LinkedBookID)
	require.NotNil(t, res.LinkedBook)
	assert.Equal(t, "Linked Book", res.LinkedBook.Title)
	assert.Equal(t, "to_read", res.LinkedBook.Status)
}

func TestCreateLearningPath_LinkedFeedItemResolved(t *testing.T) {
	itemID := seedFeedItem(t, userID, "Linked Item")
	body := pathBody("Path With Linked Feed Item")
	body["resources"] = []any{map[string]any{
		"text": "", "linkedFeedItemId": itemID.String(),
	}}
	created := wantJSON[lphttp.Created](t, http.StatusCreated,
		http.MethodPost, "/paths", body)
	resp := wantJSON[lphttp.Path](t, http.StatusOK,
		http.MethodGet, "/paths/"+created.ID, nil)
	require.Len(t, resp.Resources, 1)
	res := resp.Resources[0]
	assert.Equal(t, itemID.String(), res.LinkedFeedItemID)
	require.NotNil(t, res.LinkedFeedItem)
	assert.Equal(t, "Linked Item", res.LinkedFeedItem.Title)
}

// TestCreateLearningPath_LinkedBookForeignOwnerRejected: another user's
// linked_book_id is rejected, never persisted.
func TestCreateLearningPath_LinkedBookForeignOwnerRejected(t *testing.T) {
	bookID := seedLibraryBook(t, "a-different-user", "Foreign Book")
	body := pathBody("Path With Foreign Book")
	body["resources"] = []any{map[string]any{
		"text": "", "linkedBookId": bookID.String(),
	}}
	status, _ := sendJSON(t, http.MethodPost, "/paths", body)
	assert.Equal(t, http.StatusUnprocessableEntity, status)
}

// TestCreateLearningPath_LinkedFeedItemForeignOwnerRejected: feeds variant.
func TestCreateLearningPath_LinkedFeedItemForeignOwnerRejected(t *testing.T) {
	itemID := seedFeedItem(t, "a-different-user", "Foreign Item")
	body := pathBody("Path With Foreign Item")
	body["resources"] = []any{map[string]any{
		"text": "", "linkedFeedItemId": itemID.String(),
	}}
	status, _ := sendJSON(t, http.MethodPost, "/paths", body)
	assert.Equal(t, http.StatusUnprocessableEntity, status)
}

// TestCreateLearningPath_LinkedBookUnknownIDRejected: a nonexistent
// linked_book_id is rejected too.
func TestCreateLearningPath_LinkedBookUnknownIDRejected(t *testing.T) {
	body := pathBody("Path With Unknown Book")
	body["resources"] = []any{map[string]any{
		"text": "", "linkedBookId": uuid.New().String(),
	}}
	status, _ := sendJSON(t, http.MethodPost, "/paths", body)
	assert.Equal(t, http.StatusUnprocessableEntity, status)
}

func TestUpdateLearningPath_LinkedBookForeignOwnerRejected(t *testing.T) {
	created := wantJSON[lphttp.Created](t, http.StatusCreated,
		http.MethodPost, "/paths", pathBody("Path To Update With Foreign Book"))
	pathID := created.ID

	bookID := seedLibraryBook(t, "a-different-user", "Foreign Update Book")
	body := pathBody("Updated")
	body["resources"] = []any{map[string]any{
		"text": "", "linkedBookId": bookID.String(),
	}}
	status, _ := sendJSON(t, http.MethodPut, "/paths/"+pathID, body)
	assert.Equal(t, http.StatusUnprocessableEntity, status)
}
