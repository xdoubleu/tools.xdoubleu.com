package books_test

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	booksv1 "tools.xdoubleu.com/gen/books/v1"
	"tools.xdoubleu.com/platform/api/testhelper"
)

func addTestBookWithISBN(t *testing.T, title, isbn string) *domain.UserBook {
	t.Helper()
	ext := services.SourceProposal{ //nolint:exhaustruct //optional fields not needed
		Source:   "manual",
		Title:    title,
		Authors:  []string{"Coverage Author"},
		ISBN13:   isbn,
		CoverURL: "https://example.com/cover.jpg",
	}
	ub, err := testApp.TestSeeds().Services.Books.AddToLibrary(
		context.Background(), userID, ext, domain.StatusToRead, []string{},
	)
	require.NoError(t, err)
	require.NotNil(t, ub)
	return ub
}

// TestConnectGetLibrary_WithVariousBooksAndShelves covers reading/read
// buckets, ratings, custom shelf sorting, and tags not leaking into shelves.
func TestConnectGetLibrary_WithVariousBooksAndShelves(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	uid := uuid.New().String()[:8]

	bookA := addTestBookWithISBN(t, "CovReading-"+uid, "9780000000001")
	bookB := addTestBookWithISBN(t, "CovRead-"+uid, "9780000000002")
	bookC := addTestBookWithISBN(t, "CovNilRating-"+uid, "9780000000003")

	readingReq := &booksv1.UpdateBookStatusRequest{
		BookId: bookA.BookID.String(), Status: domain.StatusReading,
	}
	_, err := newBooksTestClient(
		t,
	).UpdateBookStatus(testhelper.WithCookie(ctx, accessToken.String()), readingReq)
	require.NoError(t, err)

	readReq := &booksv1.UpdateBookStatusRequest{
		BookId: bookB.BookID.String(), Status: domain.StatusRead, Rating: "4",
	}
	_, err = newBooksTestClient(
		t,
	).UpdateBookStatus(testhelper.WithCookie(ctx, accessToken.String()), readReq)
	require.NoError(t, err)

	tagReq := &booksv1.ToggleTagRequest{
		BookId: bookA.BookID.String(), Tag: "cov-user-tag",
	}
	_, err = newBooksTestClient(
		t,
	).ToggleTag(testhelper.WithCookie(ctx, accessToken.String()), tagReq)
	require.NoError(t, err)

	bookD := addTestBookWithISBN(t, "CovCustomA-"+uid, "9780000000004")
	bookE := addTestBookWithISBN(t, "CovCustomB-"+uid, "9780000000005")
	for _, tc := range []struct {
		book   *domain.UserBook
		status string
	}{
		{bookC, "alpha-shelf"},
		{bookD, "beta-shelf"},
		{bookE, "gamma-shelf"},
	} {
		statusReq := &booksv1.UpdateBookStatusRequest{
			BookId: tc.book.BookID.String(), Status: tc.status,
		}
		_, err = newBooksTestClient(
			t,
		).UpdateBookStatus(testhelper.WithCookie(ctx, accessToken.String()), statusReq)
		require.NoError(t, err)
	}

	libReq := &booksv1.GetLibraryRequest{}
	resp, err := newBooksTestClient(
		t,
	).GetLibrary(testhelper.WithCookie(ctx, accessToken.String()), libReq)
	require.NoError(t, err)
	assert.NotNil(t, resp.Library)
	assert.NotEmpty(t, resp.Library.Finished)
	assert.NotEmpty(t, resp.Library.Shelves)
	for _, shelf := range resp.Library.Shelves {
		assert.NotEqual(t, "cov-user-tag", shelf.Name,
			"user tag must not appear as a shelf")
	}
}

// TestConnectUpdateBookStatus_ZeroRating covers parseRating's "0" branch.
func TestConnectUpdateBookStatus_ZeroRating(t *testing.T) {
	book := addTestBook(t, "ZeroRatingBook")
	require.NotNil(t, book)

	client := newBooksTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := &booksv1.UpdateBookStatusRequest{
		BookId:    book.BookID.String(),
		Status:    domain.StatusReading,
		Favourite: false,
		Rating:    "0",
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())
	_, err := client.UpdateBookStatus(ctx, req)
	require.NoError(t, err)
}

// TestConnectUpdateBookStatus_NegativeRating covers parseRating's n<=0 branch.
func TestConnectUpdateBookStatus_NegativeRating(t *testing.T) {
	book := addTestBook(t, "NegativeRatingBook")
	require.NotNil(t, book)

	client := newBooksTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := &booksv1.UpdateBookStatusRequest{
		BookId:    book.BookID.String(),
		Status:    domain.StatusReading,
		Favourite: false,
		Rating:    "-1",
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())
	_, err := client.UpdateBookStatus(ctx, req)
	require.NoError(t, err)
}

// TestConnectUpdateBookStatus_OutOfRangeRating: n>5 must not reach the DB CHECK
// as a 500.
func TestConnectUpdateBookStatus_OutOfRangeRating(t *testing.T) {
	book := addTestBook(t, "OutOfRangeRatingBook")
	require.NotNil(t, book)

	client := newBooksTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := &booksv1.UpdateBookStatusRequest{
		BookId:    book.BookID.String(),
		Status:    domain.StatusReading,
		Favourite: false,
		Rating:    "6",
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())
	_, err := client.UpdateBookStatus(ctx, req)
	require.NoError(t, err)
}

// assertFinishedAtDates compares by date only: the DB session timezone sets
// the offset.
func assertFinishedAtDates(t *testing.T, got []string, wantDates ...string) {
	t.Helper()
	require.Len(t, got, len(wantDates))
	for i, raw := range got {
		parsed, err := time.Parse(time.RFC3339, raw)
		require.NoError(t, err)
		assert.Equal(t, wantDates[i], parsed.Format(time.DateOnly))
	}
}

// TestConnectUpdateFinishedAt_OverwritesDates covers set, replace and clear.
func TestConnectUpdateFinishedAt_OverwritesDates(t *testing.T) {
	book := addTestBook(t, "FinishedAtEditBook")
	require.NotNil(t, book)

	client := newBooksTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	setReq := &booksv1.UpdateFinishedAtRequest{
		BookId:     book.BookID.String(),
		FinishedAt: []string{"2024-01-15", "2024-06-01"},
	}
	_, err := client.UpdateFinishedAt(
		testhelper.WithCookie(ctx, accessToken.String()),
		setReq,
	)
	require.NoError(t, err)

	getReq := &booksv1.SearchLibraryRequest{Query: "FinishedAtEditBook"}
	searchResp, err := client.SearchLibrary(
		testhelper.WithCookie(ctx, accessToken.String()),
		getReq,
	)
	require.NoError(t, err)
	require.Len(t, searchResp.Books, 1)
	assertFinishedAtDates(
		t,
		searchResp.Books[0].FinishedAt,
		"2024-01-15",
		"2024-06-01",
	)

	replaceReq := &booksv1.UpdateFinishedAtRequest{
		BookId:     book.BookID.String(),
		FinishedAt: []string{"2024-12-25"},
	}
	_, err = client.UpdateFinishedAt(
		testhelper.WithCookie(ctx, accessToken.String()),
		replaceReq,
	)
	require.NoError(t, err)

	searchResp, err = client.SearchLibrary(
		testhelper.WithCookie(ctx, accessToken.String()),
		getReq,
	)
	require.NoError(t, err)
	require.Len(t, searchResp.Books, 1)
	assertFinishedAtDates(t, searchResp.Books[0].FinishedAt, "2024-12-25")

	clearReq := &booksv1.UpdateFinishedAtRequest{
		BookId: book.BookID.String(),
	}
	_, err = client.UpdateFinishedAt(
		testhelper.WithCookie(ctx, accessToken.String()),
		clearReq,
	)
	require.NoError(t, err)

	searchResp, err = client.SearchLibrary(
		testhelper.WithCookie(ctx, accessToken.String()),
		getReq,
	)
	require.NoError(t, err)
	require.Len(t, searchResp.Books, 1)
	assert.Empty(t, searchResp.Books[0].FinishedAt)
}

// TestConnectUpdateFinishedAt_InvalidDate covers the date-parse error path.
func TestConnectUpdateFinishedAt_InvalidDate(t *testing.T) {
	book := addTestBook(t, "FinishedAtInvalidDateBook")
	require.NotNil(t, book)

	client := newBooksTestClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := &booksv1.UpdateFinishedAtRequest{
		BookId:     book.BookID.String(),
		FinishedAt: []string{"not-a-date"},
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())
	_, err := client.UpdateFinishedAt(ctx, req)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

// TestConnectGetLibrary_FormatsPopulated checks Formats on GetLibrary.
func TestConnectGetLibrary_FormatsPopulated(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	uid := uuid.New().String()[:8]
	book := addTestBookWithISBN(t, "FormatsBook-"+uid, "9780000099001")

	pdfFile := domain.BookFile{ //nolint:exhaustruct //optional nullable fields omitted
		BookID:     book.BookID,
		UserID:     userID,
		Format:     domain.FileFormatPDF,
		StorageKey: "users/test/books/pdf/formats-lib.pdf",
		SizeBytes:  512,
		Status:     domain.FileStatusReady,
	}
	_, err := testApp.TestSeeds().Repositories.BookFiles.Insert(ctx, pdfFile)
	require.NoError(t, err)

	libReq := &booksv1.GetLibraryRequest{}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())
	resp, err := newBooksTestClient(t).GetLibrary(ctx, libReq)
	require.NoError(t, err)
	require.NotNil(t, resp.Library)

	var found bool
	for _, ub := range resp.Library.Wishlist {
		if ub.BookId == book.BookID.String() {
			assert.Contains(t, ub.Formats, domain.FileFormatPDF)
			assert.NotContains(t, ub.Formats, domain.FileFormatEPUB)
			found = true
			break
		}
	}
	assert.True(t, found, "expected book in wishlist")
}
