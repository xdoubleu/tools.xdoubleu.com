package books_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/apps/books/api/internal/services/storage"
	booksv1 "tools.xdoubleu.com/gen/books/v1"
	"tools.xdoubleu.com/internal/kit/testhelper"
)

// removeBookUser is an isolated user ID to avoid collisions with other tests.
const removeBookUser = "remove-book-test-user"

func cleanupRemoveBookUser(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		_, _ = testDB.Exec(context.Background(),
			`DELETE FROM books.user_books WHERE user_id = $1`, removeBookUser)
		_, _ = testDB.Exec(context.Background(),
			`DELETE FROM books.book_files WHERE user_id = $1`, removeBookUser)
		_, _ = testDB.Exec(
			context.Background(),
			`DELETE FROM books.book_reading_state WHERE user_id = $1`,
			removeBookUser,
		)
	})
}

func TestRemoveFromLibrary_Service_CancelledContext_ReturnsError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately so the first DB call fails

	err := testApp.TestSeeds().Services.Books.RemoveFromLibrary(
		ctx, removeBookUser, uuid.New(),
	)
	require.Error(t, err)
}

func TestRemoveFromLibrary_Service_DeletesUserBook(t *testing.T) {
	cleanupRemoveBookUser(t)
	book, err := testApp.TestSeeds().Services.Books.AddToLibrary(
		context.Background(), removeBookUser,
		services.SourceProposal{ //nolint:exhaustruct //only required fields
			Source:   "manual",
			Title:    "RemoveBookOnly",
			Authors:  []string{"Remove Author"},
			ISBN13:   "9780316769488",
			CoverURL: "https://example.com/cover.jpg",
		},
		domain.StatusToRead,
		[]string{},
	)
	require.NoError(t, err)

	err = testApp.TestSeeds().Services.Books.RemoveFromLibrary(
		context.Background(), removeBookUser, book.BookID,
	)
	require.NoError(t, err)

	var count int
	err = testDB.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM books.user_books WHERE user_id = $1 AND book_id = $2`,
		removeBookUser, book.BookID,
	).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 0, count)
}

func TestRemoveFromLibrary_Service_LastReference_DeletesOrphanCatalogRow(t *testing.T) {
	cleanupRemoveBookUser(t)
	book, err := testApp.TestSeeds().Services.Books.AddToLibrary(
		context.Background(), removeBookUser,
		services.SourceProposal{ //nolint:exhaustruct //only required fields
			Source:   "manual",
			Title:    "RemoveBookOrphan",
			Authors:  []string{"Remove Author"},
			ISBN13:   "9780316769489",
			CoverURL: "https://example.com/cover.jpg",
		},
		domain.StatusToRead,
		[]string{},
	)
	require.NoError(t, err)

	err = testApp.TestSeeds().Services.Books.RemoveFromLibrary(
		context.Background(), removeBookUser, book.BookID,
	)
	require.NoError(t, err)

	var count int
	err = testDB.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM books.books WHERE id = $1`, book.BookID,
	).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 0, count, "orphaned catalog row should be deleted")
}

func TestRemoveFromLibrary_Service_OtherUserStillHas_KeepsCatalogRowAndFile(
	t *testing.T,
) {
	cleanupRemoveBookUser(t)

	// Seed the shared book for the primary test user, then add removeBookUser
	// to the same book's library so it is shared.
	shared := addTestBookWithISBN(t, "RemoveBookShared", "9780316769490")
	err := testApp.TestSeeds().Repositories.Books.UpsertUserBook(
		context.Background(),
		domain.UserBook{ //nolint:exhaustruct //optional fields
			UserID: removeBookUser,
			BookID: shared.BookID,
			Status: domain.StatusToRead,
			Tags:   []string{},
		},
	)
	require.NoError(t, err)

	err = testApp.TestSeeds().Services.Books.RemoveFromLibrary(
		context.Background(), removeBookUser, shared.BookID,
	)
	require.NoError(t, err)

	// removeBookUser's entry is gone.
	var count int
	err = testDB.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM books.user_books WHERE user_id = $1 AND book_id = $2`,
		removeBookUser, shared.BookID,
	).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 0, count)

	// The catalog row survives because the other user still references it.
	err = testDB.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM books.books WHERE id = $1`, shared.BookID,
	).Scan(&count)
	require.NoError(t, err)
	assert.Equal(
		t,
		1,
		count,
		"catalog row must survive while another user references it",
	)
}

func TestRemoveFromLibrary_Service_DeletesR2ObjectWhenUnreferenced(t *testing.T) {
	cleanupRemoveBookUser(t)
	localFake := fakeStore

	seedBookInLibrary(
		t,
		removeBookUser,
		"RemoveFileBook",
		"Remove Author",
		"9780316769491",
	)

	data := buildEPUBBytes("RemoveFileBook", "Remove Author", "9780316769491")
	result, err := simulateUpload(
		context.Background(), t, removeBookUser,
		"remove-test.epub", "application/epub+zip", data, localFake,
	)
	require.NoError(t, err)
	require.NotNil(t, result)
	storageKey := result.BookFile.StorageKey

	exists, err := localFake.Exists(context.Background(), storageKey)
	require.NoError(t, err)
	assert.True(t, exists, "uploaded object should exist before removal")

	err = testApp.TestSeeds().Services.Books.RemoveFromLibrary(
		context.Background(), removeBookUser, result.BookFile.BookID,
	)
	require.NoError(t, err)

	exists, err = localFake.Exists(context.Background(), storageKey)
	require.NoError(t, err)
	assert.False(t, exists, "object should be gone after the last reference is removed")
}

func TestRemoveFromLibrary_Service_SharedStorageKey_KeepsR2Object(t *testing.T) {
	cleanupRemoveBookUser(t)
	book := addUniqueBook(t)
	const sharedKey = "books/shared/remove-test-shared.epub"
	fakeStore.PutAt(sharedKey, []byte("shared content"), time.Now())

	// Two users' book_files rows point at the same content-addressed storage
	// key (as happens with cross-user dedup on upload).
	_, err := testApp.TestSeeds().Repositories.BookFiles.Insert(
		context.Background(),
		domain.BookFile{ //nolint:exhaustruct //optional fields omitted
			BookID:     book.ID,
			UserID:     removeBookUser,
			Format:     domain.FileFormatEPUB,
			StorageKey: sharedKey,
			SizeBytes:  512,
			Status:     domain.FileStatusReady,
		},
	)
	require.NoError(t, err)
	_, err = testApp.TestSeeds().Repositories.BookFiles.Insert(
		context.Background(),
		domain.BookFile{ //nolint:exhaustruct //optional fields omitted
			BookID:     book.ID,
			UserID:     userID,
			Format:     domain.FileFormatEPUB,
			StorageKey: sharedKey,
			SizeBytes:  512,
			Status:     domain.FileStatusReady,
		},
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testDB.Exec(context.Background(),
			`DELETE FROM books.book_files WHERE user_id = $1 AND storage_key = $2`,
			userID, sharedKey)
	})
	err = testApp.TestSeeds().Repositories.Books.UpsertUserBook(
		context.Background(),
		domain.UserBook{ //nolint:exhaustruct //optional fields
			UserID: removeBookUser,
			BookID: book.ID,
			Status: domain.StatusToRead,
			Tags:   []string{},
		},
	)
	require.NoError(t, err)
	err = testApp.TestSeeds().Repositories.Books.UpsertUserBook(
		context.Background(),
		domain.UserBook{ //nolint:exhaustruct //optional fields
			UserID: userID,
			BookID: book.ID,
			Status: domain.StatusToRead,
			Tags:   []string{},
		},
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testDB.Exec(context.Background(),
			`DELETE FROM books.user_books WHERE user_id = $1 AND book_id = $2`,
			userID, book.ID)
	})

	err = testApp.TestSeeds().Services.Books.RemoveFromLibrary(
		context.Background(), removeBookUser, book.ID,
	)
	require.NoError(t, err)

	exists, err := fakeStore.Exists(context.Background(), sharedKey)
	require.NoError(t, err)
	assert.True(t, exists, "object referenced by another user's file must survive")

	var count int
	err = testDB.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM books.user_books WHERE user_id = $1 AND book_id = $2`,
		userID, book.ID,
	).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 1, count, "other user's library entry must survive")
}

// TestRemoveFromLibrary_Service_R2DeleteFailsAfterRetries_LogsErrorButSucceeds
// exercises RemoveFromLibrary's best-effort R2 cleanup: a delete that keeps
// failing (exhausting objectstore.DeleteWithRetry's attempts) must not fail
// the overall library removal — the object is left for the daily storage
// scan to catch.
func TestRemoveFromLibrary_Service_R2DeleteFailsAfterRetries_LogsErrorButSucceeds(
	t *testing.T,
) {
	cleanupRemoveBookUser(t)
	storage.SetBackoffBase(time.Millisecond)
	t.Cleanup(func() { storage.SetBackoffBase(500 * time.Millisecond) })

	seedBookInLibrary(
		t,
		removeBookUser,
		"RemoveFileBookDeleteFails",
		"Remove Author",
		"9780316769493",
	)

	data := buildEPUBBytes(
		"RemoveFileBookDeleteFails",
		"Remove Author",
		"9780316769493",
	)
	result, err := simulateUpload(
		context.Background(), t, removeBookUser,
		"remove-fail-test.epub", "application/epub+zip", data, fakeStore,
	)
	require.NoError(t, err)
	require.NotNil(t, result)
	storageKey := result.BookFile.StorageKey

	fakeStore.FailNextDeletes(4, errors.New("transient R2 failure"))

	err = testApp.TestSeeds().Services.Books.RemoveFromLibrary(
		context.Background(), removeBookUser, result.BookFile.BookID,
	)
	require.NoError(t, err, "a leaked R2 object must not fail the library removal")

	exists, err := fakeStore.Exists(context.Background(), storageKey)
	require.NoError(t, err)
	assert.True(t, exists, "object survives once every retry attempt fails")

	var count int
	err = testDB.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM books.book_files WHERE storage_key = $1`, storageKey,
	).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 0, count, "the DB row is still deleted despite the R2 failure")
}

func TestConnectRemoveBook_OK(t *testing.T) {
	book, err := testApp.TestSeeds().Services.Books.AddToLibrary(
		context.Background(), userID,
		services.SourceProposal{ //nolint:exhaustruct //only required fields
			Source:   "manual",
			Title:    "RemoveHandlerBook",
			Authors:  []string{"H Author"},
			ISBN13:   "9780316769492",
			CoverURL: "https://example.com/cover.jpg",
		},
		domain.StatusToRead,
		[]string{},
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testDB.Exec(context.Background(),
			`DELETE FROM books.user_books WHERE user_id = $1 AND book_id = $2`,
			userID, book.BookID)
	})

	client := newBooksTestClient(t)
	req := &booksv1.RemoveBookRequest{BookId: book.BookID.String()}
	_, err = client.RemoveBook(
		testhelper.WithCookie(context.Background(), accessToken.String()),
		req,
	)
	require.NoError(t, err)

	var count int
	err = testDB.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM books.user_books WHERE user_id = $1 AND book_id = $2`,
		userID, book.BookID,
	).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 0, count)
}

func TestConnectRemoveBook_InvalidBookID(t *testing.T) {
	client := newBooksTestClient(t)
	req := &booksv1.RemoveBookRequest{BookId: "not-a-uuid"}
	_, err := client.RemoveBook(
		testhelper.WithCookie(context.Background(), accessToken.String()),
		req,
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}
