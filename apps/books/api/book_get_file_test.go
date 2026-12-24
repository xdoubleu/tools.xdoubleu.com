package books_test

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services/conversion"
	booksv1 "tools.xdoubleu.com/gen/books/v1"
	"tools.xdoubleu.com/internal/kit/database"
)

// uploadFileForOwner provides a (bookFile, bookID) pair for tests that need a
// stored file. For EPUB, the book is pre-seeded in the library so recognition
// succeeds. For PDF (and other formats), the book_files row is inserted
// directly — bare PDFs carry no parseable metadata so the upload service would
// reject them.
func uploadFileForOwner(
	t *testing.T,
	ownerID string,
	format string,
) (*domain.BookFile, uuid.UUID) {
	t.Helper()
	switch format {
	case domain.FileFormatEPUB:
		title := "GetFileBook-" + uuid.NewString()
		seedBookInLibrary(t, ownerID, title, "Author", "")
		data := buildEPUBBytes(title, "Author", "")
		result, err := uploadViaTestApp(
			t, ownerID, "test.epub", data,
		)
		require.NoError(t, err)
		return result.BookFile, result.UserBook.BookID
	default:
		// Insert the PDF row directly so recognition is not required.
		book := addUniqueBook(t)
		// Ensure the user_books row exists (required by tag/status services).
		require.NoError(t, testApp.TestSeeds().Repositories.Books.UpsertUserBook(
			context.Background(),
			domain.UserBook{ //nolint:exhaustruct //optional fields
				UserID:         ownerID,
				BookID:         book.ID,
				Status:         domain.StatusToRead,
				Tags:           []string{},
				ShelfPositions: map[string]int{},
			},
		))
		key := fmt.Sprintf("books/pdf-test-%s.pdf", uuid.NewString())
		require.NoError(t, fakeStore.Put(
			context.Background(), key,
			bytes.NewReader([]byte("%PDF-fake")), 9, "application/pdf",
		))
		f := domain.BookFile{ //nolint:exhaustruct //optional fields omitted
			BookID:     book.ID,
			UserID:     ownerID,
			Format:     domain.FileFormatPDF,
			StorageKey: key,
			SizeBytes:  9,
			Status:     domain.FileStatusReady,
		}
		bf, err := testApp.TestSeeds().Repositories.BookFiles.Insert(
			context.Background(),
			f,
		)
		require.NoError(t, err)
		return bf, book.ID
	}
}

// insertKEPUBRow inserts a ready, current-version KEPUB book_file row
// directly (no objectstore entry). Use insertStaleKEPUBRow for a row that
// should be treated as needing regeneration.
func insertKEPUBRow(t *testing.T, bookID uuid.UUID, ownerID string) {
	t.Helper()
	insertKEPUBRowWithVersion(
		t, bookID, ownerID, conversion.CurrentKEPUBConverterVersion(),
	)
}

// insertStaleKEPUBRow inserts a ready KEPUB book_file row stamped with a
// converter version older than current, simulating a book converted before
// a pipeline fix.
func insertStaleKEPUBRow(t *testing.T, bookID uuid.UUID, ownerID string) {
	t.Helper()
	insertKEPUBRowWithVersion(t, bookID, ownerID, 0)
}

func insertKEPUBRowWithVersion(
	t *testing.T,
	bookID uuid.UUID,
	ownerID string,
	converterVersion int16,
) {
	t.Helper()
	key := "users/" + ownerID + "/books/" + bookID.String() + "/derived.kepub"
	f := domain.BookFile{ //nolint:exhaustruct //optional fields omitted
		BookID:           bookID,
		UserID:           ownerID,
		Format:           domain.FileFormatKEPUB,
		StorageKey:       key,
		SizeBytes:        8,
		Status:           domain.FileStatusReady,
		ConverterVersion: converterVersion,
	}
	_, err := testApp.TestSeeds().Repositories.BookFiles.Insert(context.Background(), f)
	require.NoError(t, err)
}

// --- service-level tests ---

func TestGetBookFile_ByFormat_EPUB_Found(t *testing.T) {
	bf, bookID := uploadFileForOwner(t, userID, domain.FileFormatEPUB)
	require.Equal(t, domain.FileFormatEPUB, bf.Format)

	result, err := testApp.TestSeeds().Services.Books.GetBookFile(
		context.Background(), userID, bookID, domain.FileFormatEPUB,
	)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.NotEmpty(t, result.URL)
	assert.Equal(t, domain.FileFormatEPUB, result.Format)
	assert.False(t, result.ExpiresAt.IsZero())
}

func TestGetBookFile_ByFormat_PDF_Found(t *testing.T) {
	bf, bookID := uploadFileForOwner(t, userID, domain.FileFormatPDF)
	require.Equal(t, domain.FileFormatPDF, bf.Format)

	result, err := testApp.TestSeeds().Services.Books.GetBookFile(
		context.Background(), userID, bookID, domain.FileFormatPDF,
	)
	require.NoError(t, err)
	assert.Equal(t, domain.FileFormatPDF, result.Format)
	assert.NotEmpty(t, result.URL)
}

func TestGetBookFile_NoFormat_FindsPrimary(t *testing.T) {
	_, bookID := uploadFileForOwner(t, userID, domain.FileFormatPDF)

	result, err := testApp.TestSeeds().Services.Books.GetBookFile(
		context.Background(), userID, bookID, "",
	)
	require.NoError(t, err)
	assert.Equal(t, domain.FileFormatPDF, result.Format)
	assert.NotEmpty(t, result.URL)
}

func TestGetBookFile_NoFormat_SkipsKEPUB(t *testing.T) {
	// Only a KEPUB row in the DB — no pdf/epub — must return NotFound.
	book := addUniqueBook(t)
	insertKEPUBRow(t, book.ID, userID)

	_, err := testApp.TestSeeds().Services.Books.GetBookFile(
		context.Background(), userID, book.ID, "",
	)
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
}

func TestGetBookFile_NoFile_ReturnsNotFound(t *testing.T) {
	book := addUniqueBook(t)

	_, err := testApp.TestSeeds().Services.Books.GetBookFile(
		context.Background(), userID, book.ID, domain.FileFormatEPUB,
	)
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
}

// TestGetBookFile_OtherUserBook_ReturnsNotFound verifies IDOR protection:
// user B must receive NotFound (not PermissionDenied) for user A's file.
func TestGetBookFile_OtherUserBook_ReturnsNotFound(t *testing.T) {
	_, bookID := uploadFileForOwner(t, userID, domain.FileFormatEPUB)

	const otherUser = "other-user-idor-check-getfile"
	_, err := testApp.TestSeeds().Services.Books.GetBookFile(
		context.Background(), otherUser, bookID, domain.FileFormatEPUB,
	)
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
}

func TestGetBookFile_UnknownBookID_ReturnsNotFound(t *testing.T) {
	_, err := testApp.TestSeeds().Services.Books.GetBookFile(
		context.Background(), userID, uuid.New(), "",
	)
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
}

// --- handler-level tests ---

func TestConnectGetBookFile_OK(t *testing.T) {
	client := newBooksTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, bookID := uploadFileForOwner(t, userID, domain.FileFormatEPUB)

	req := &booksv1.GetBookFileRequest{
		BookId: bookID.String(),
		Format: domain.FileFormatEPUB,
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	resp, err := client.GetBookFile(ctx, req)
	require.NoError(t, err)
	assert.NotEmpty(t, resp.Url)
	assert.NotEmpty(t, resp.ExpiresAt)
	assert.Equal(t, domain.FileFormatEPUB, resp.Format)
}

func TestConnectGetBookFile_NoFormat_OK(t *testing.T) {
	client := newBooksTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, bookID := uploadFileForOwner(t, userID, domain.FileFormatPDF)

	req := &booksv1.GetBookFileRequest{
		BookId: bookID.String(),
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	resp, err := client.GetBookFile(ctx, req)
	require.NoError(t, err)
	assert.Equal(t, domain.FileFormatPDF, resp.Format)
}

func TestConnectGetBookFile_NotFound(t *testing.T) {
	client := newBooksTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := &booksv1.GetBookFileRequest{
		BookId: uuid.NewString(),
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	_, err := client.GetBookFile(ctx, req)
	require.Error(t, err)
	var connectErr *connect.Error
	require.ErrorAs(t, err, &connectErr)
	assert.Equal(t, connect.CodeNotFound, connectErr.Code())
}

func TestConnectGetBookFile_InvalidBookID(t *testing.T) {
	client := newBooksTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := &booksv1.GetBookFileRequest{
		BookId: "not-a-uuid",
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	_, err := client.GetBookFile(ctx, req)
	require.Error(t, err)
	var connectErr *connect.Error
	require.ErrorAs(t, err, &connectErr)
	assert.Equal(t, connect.CodeInvalidArgument, connectErr.Code())
}
