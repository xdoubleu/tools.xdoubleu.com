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

// seedLibraryBookWithProgress stages a books library entry owned by owner via
// SQL with the given progress_percent.
func seedLibraryBookWithProgress(
	t *testing.T, owner string, title string, progressPercent int,
) uuid.UUID {
	t.Helper()
	ctx := context.Background()

	var bookID uuid.UUID
	err := testDB.QueryRow(ctx, `
		INSERT INTO books.books (title) VALUES ($1) RETURNING id
	`, title).Scan(&bookID)
	require.NoError(t, err)

	_, err = testDB.Exec(ctx, `
		INSERT INTO books.user_books
		(user_id, book_id, status, progress_mode, progress_percent)
		VALUES ($1, $2, 'reading', 'percent', $3)
	`, owner, bookID, progressPercent)
	require.NoError(t, err)

	return bookID
}

// updateBookProgress rewrites a book's progress_percent, simulating the
// reading app advancing it between reads.
func updateBookProgress(t *testing.T, bookID uuid.UUID, progressPercent int) {
	t.Helper()
	_, err := testDB.Exec(context.Background(), `
		UPDATE books.user_books SET progress_percent = $1 WHERE book_id = $2
	`, progressPercent, bookID)
	require.NoError(t, err)
}

// deletePath removes a path, keeping the shared test user's DB clean.
func deletePath(t *testing.T, pathID string) {
	_, err := testDB.Exec(context.Background(), `
		DELETE FROM learningpaths.learning_paths WHERE id = $1
	`, pathID)
	require.NoError(t, err)
}

// TestBookLinkedItem_PartialThenCompleteRoundsTrip: a book-linked item reads
// complete only when the linked book is at 100%; below that it's incomplete,
// ignoring any stored manual value. Seeds the book below, confirms, advances
// to 100%, confirms it flips. This is backfill-aware: the item is created
// (as a fresh create would) and then the book's progress is updated, the same
// shape existing rows predating a migration would take.
func TestBookLinkedItem_PartialThenCompleteRoundsTrip(t *testing.T) {
	bookID := seedLibraryBookWithProgress(t, userID, "Book Completion", 40)

	created := wantJSON[lphttp.Created](t, http.StatusCreated,
		http.MethodPost, "/paths", map[string]any{
			"title": "Reading Path", "goal": "", "routine": "",
			"modules": []any{map[string]any{
				"title": "M1",
				"items": []any{map[string]any{
					"type":         "read",
					"description":  "Read the book",
					"linkedBookId": bookID.String(),
				}},
			}},
			"resources": []any{},
		})
	pathID := created.ID
	defer deletePath(t, pathID)

	got := wantJSON[lphttp.Path](t, http.StatusOK,
		http.MethodGet, "/paths/"+pathID, nil)
	item := got.Modules[0].Items[0]
	assert.False(t, item.Completed)
	assert.Equal(t, bookID.String(), item.LinkedBookID)
	require.NotNil(t, item.LinkedBook)
	assert.Equal(t, "Book Completion", item.LinkedBook.Title)
	assert.Equal(t, 40, item.LinkedBook.ProgressPercent)

	// A manual toggle on a book-linked item is rejected; completion is derived.
	status, _ := sendJSON(t, http.MethodPut,
		"/items/"+item.ID+"/completed", map[string]any{"completed": true})
	require.Equal(t, http.StatusUnprocessableEntity, status)

	// Advance the book to 100% — the item flips complete with no manual toggle.
	updateBookProgress(t, bookID, 100)
	got = wantJSON[lphttp.Path](t, http.StatusOK,
		http.MethodGet, "/paths/"+pathID, nil)
	assert.True(t, got.Modules[0].Items[0].Completed)
}

// TestProgressCountsReflectBookLinkedItems: a path's completion counts derive
// completion from the linked book, so a partial book doesn't count toward
// completed items but a finished one does.
func TestProgressCountsReflectBookLinkedItems(t *testing.T) {
	bookID := seedLibraryBookWithProgress(t, userID, "Progress Book", 100)
	created := wantJSON[lphttp.Created](t, http.StatusCreated,
		http.MethodPost, "/paths", map[string]any{
			"title": "Counting Path", "goal": "", "routine": "",
			"modules": []any{map[string]any{
				"title": "M1",
				"items": []any{
					map[string]any{
						"type":         "read",
						"description":  "automatic",
						"linkedBookId": bookID.String(),
					},
					map[string]any{
						"type": "do", "description": "manual, uncompleted",
					},
				},
			}},
			"resources": []any{},
		})
	pathID := created.ID
	defer deletePath(t, pathID)

	got := wantJSON[lphttp.Path](t, http.StatusOK,
		http.MethodGet, "/paths/"+pathID, nil)
	assert.Equal(t, int32(2), got.ItemCount)
	assert.Equal(t, int32(1), got.CompletedCount)
}

// TestBookLinkedItem_NonBookItemsKeepManualToggle: items without a linked
// book keep their stored completed flag and support the completed endpoint.
func TestBookLinkedItem_NonBookItemsKeepManualToggle(t *testing.T) {
	created := wantJSON[lphttp.Created](t, http.StatusCreated,
		http.MethodPost, "/paths", map[string]any{
			"title": "Manual Path", "goal": "", "routine": "",
			"modules": []any{map[string]any{
				"title": "M1",
				"items": []any{
					map[string]any{"type": "do", "description": "manual item"},
				},
			}},
			"resources": []any{},
		})
	pathID := created.ID
	defer deletePath(t, pathID)
	got := wantJSON[lphttp.Path](t, http.StatusOK,
		http.MethodGet, "/paths/"+pathID, nil)
	itemID := got.Modules[0].Items[0].ID

	status, raw := sendJSON(t, http.MethodPut,
		"/items/"+itemID+"/completed", map[string]any{"completed": true})
	require.Equal(t, http.StatusNoContent, status, string(raw))

	got = wantJSON[lphttp.Path](t, http.StatusOK,
		http.MethodGet, "/paths/"+pathID, nil)
	assert.True(t, got.Modules[0].Items[0].Completed)
}

// TestBookLinkedItem_UnknownBookRejected: a linked_book_id that doesn't
// resolve is rejected at authoring, never persisted.
func TestBookLinkedItem_UnknownBookRejected(t *testing.T) {
	body := pathBody("Bad Book Path")
	body["modules"] = []any{map[string]any{
		"title": "M1",
		"items": []any{map[string]any{
			"type":         "read",
			"description":  "bad",
			"linkedBookId": uuid.New().String(),
		}},
	}}
	status, _ := sendJSON(t, http.MethodPost, "/paths", body)
	assert.Equal(t, http.StatusUnprocessableEntity, status)
}
