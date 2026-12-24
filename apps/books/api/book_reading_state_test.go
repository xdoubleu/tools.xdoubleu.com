package books_test

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	booksv1 "tools.xdoubleu.com/gen/books/v1"
	"tools.xdoubleu.com/internal/kit/database"
	"tools.xdoubleu.com/internal/kit/testhelper"
)

func TestReadingStateRepo_Upsert_Get(t *testing.T) {
	book := addUniqueBook(t)
	ctx := context.Background()

	loc := "epubcfi(/6/4!/4/2[chap01ref]!/4[body01]/10[para05]/3:10)"
	state := domain.BookReadingState{ //nolint:exhaustruct //UpdatedAt set by DB
		UserID:   userID,
		BookID:   book.ID,
		Source:   domain.ReadingSourceWeb,
		Percent:  42,
		Location: &loc,
	}

	err := testApp.TestSeeds().Repositories.ReadingState.Upsert(ctx, state)
	require.NoError(t, err)

	got, err := testApp.TestSeeds().Repositories.ReadingState.Get(ctx, userID, book.ID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, domain.ReadingSourceWeb, got.Source)
	assert.Equal(t, 42, got.Percent)
	require.NotNil(t, got.Location)
	assert.Equal(t, loc, *got.Location)
}

func TestReadingStateRepo_Upsert_Updates(t *testing.T) {
	book := addUniqueBook(t)
	ctx := context.Background()

	err := testApp.TestSeeds().Repositories.ReadingState.Upsert(
		ctx,
		domain.BookReadingState{ //nolint:exhaustruct //UpdatedAt set by DB
			UserID:  userID,
			BookID:  book.ID,
			Source:  domain.ReadingSourceWeb,
			Percent: 10,
		},
	)
	require.NoError(t, err)

	err = testApp.TestSeeds().Repositories.ReadingState.Upsert(
		ctx,
		domain.BookReadingState{ //nolint:exhaustruct //UpdatedAt set by DB
			UserID:  userID,
			BookID:  book.ID,
			Source:  domain.ReadingSourceKobo,
			Percent: 75,
		},
	)
	require.NoError(t, err)

	got, err := testApp.TestSeeds().Repositories.ReadingState.Get(ctx, userID, book.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.ReadingSourceKobo, got.Source)
	assert.Equal(t, 75, got.Percent)
}

func TestReadingStateRepo_ListByUser(t *testing.T) {
	book1 := addUniqueBook(t)
	book2 := addUniqueBook(t)
	owner := "list-by-user-" + book1.ID.String()
	ctx := context.Background()

	require.NoError(t, testApp.TestSeeds().Repositories.ReadingState.Upsert(ctx,
		domain.BookReadingState{ //nolint:exhaustruct //UpdatedAt set by DB
			UserID:  owner,
			BookID:  book1.ID,
			Source:  domain.ReadingSourceKobo,
			Percent: 30,
		},
	))
	require.NoError(t, testApp.TestSeeds().Repositories.ReadingState.Upsert(ctx,
		domain.BookReadingState{ //nolint:exhaustruct //UpdatedAt set by DB
			UserID:  owner,
			BookID:  book2.ID,
			Source:  domain.ReadingSourceWeb,
			Percent: 80,
		},
	))

	got, err := testApp.TestSeeds().Repositories.ReadingState.ListByUser(ctx, owner)
	require.NoError(t, err)
	require.Len(t, got, 2)

	byBook := make(map[string]int, len(got))
	for _, s := range got {
		byBook[s.BookID.String()] = s.Percent
	}
	assert.Equal(t, 30, byBook[book1.ID.String()])
	assert.Equal(t, 80, byBook[book2.ID.String()])
}

func TestReadingStateRepo_ListByUser_Empty(t *testing.T) {
	ctx := context.Background()
	got, err := testApp.TestSeeds().Repositories.ReadingState.ListByUser(
		ctx,
		"no-states-user-"+uuid.NewString(),
	)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestReadingStateRepo_Get_NotFound(t *testing.T) {
	book := addUniqueBook(t)
	ctx := context.Background()

	got, err := testApp.TestSeeds().Repositories.ReadingState.Get(
		ctx,
		"nonexistent-user",
		book.ID,
	)
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
	assert.Nil(t, got)
}

func TestReadingStateRepo_Upsert_NilLocation(t *testing.T) {
	book := addUniqueBook(t)
	ctx := context.Background()

	err := testApp.TestSeeds().Repositories.ReadingState.Upsert(
		ctx,
		domain.BookReadingState{ //nolint:exhaustruct //UpdatedAt set by DB
			UserID:   userID,
			BookID:   book.ID,
			Source:   domain.ReadingSourceManual,
			Percent:  50,
			Location: nil,
		},
	)
	require.NoError(t, err)

	got, err := testApp.TestSeeds().Repositories.ReadingState.Get(ctx, userID, book.ID)
	require.NoError(t, err)
	assert.Nil(t, got.Location)
	assert.Equal(t, domain.ReadingSourceManual, got.Source)
}

func TestConnectUpdateReadingProgress_Valid(t *testing.T) {
	book := addUniqueBook(t)
	client := newBooksTestClient(t)
	ctx := context.Background()

	req := &booksv1.UpdateReadingProgressRequest{
		BookId:   book.ID.String(),
		Source:   domain.ReadingSourceWeb,
		Percent:  55,
		Location: "epubcfi(/6/2!/4/2/6:0)",
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	resp, err := client.UpdateReadingProgress(ctx, req)
	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestConnectUpdateReadingProgress_PercentClamped(t *testing.T) {
	book := addUniqueBook(t)
	client := newBooksTestClient(t)
	ctx := context.Background()

	req := &booksv1.UpdateReadingProgressRequest{
		BookId:  book.ID.String(),
		Source:  domain.ReadingSourceWeb,
		Percent: 150,
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	_, err := client.UpdateReadingProgress(ctx, req)
	require.NoError(t, err)

	got, err := testApp.TestSeeds().Repositories.ReadingState.Get(ctx, userID, book.ID)
	require.NoError(t, err)
	assert.Equal(t, 100, got.Percent)
}

func TestConnectUpdateReadingProgress_InvalidSource(t *testing.T) {
	book := addUniqueBook(t)
	client := newBooksTestClient(t)
	ctx := context.Background()

	req := &booksv1.UpdateReadingProgressRequest{
		BookId:  book.ID.String(),
		Source:  "invalid-source",
		Percent: 10,
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	_, err := client.UpdateReadingProgress(ctx, req)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestConnectUpdateReadingProgress_InvalidBookID(t *testing.T) {
	client := newBooksTestClient(t)
	ctx := context.Background()

	req := &booksv1.UpdateReadingProgressRequest{
		BookId:  "not-a-uuid",
		Source:  domain.ReadingSourceWeb,
		Percent: 10,
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	_, err := client.UpdateReadingProgress(ctx, req)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestConnectGetReadingState_Found(t *testing.T) {
	book := addUniqueBook(t)
	client := newBooksTestClient(t)
	ctx := context.Background()

	setReq := &booksv1.UpdateReadingProgressRequest{
		BookId:  book.ID.String(),
		Source:  domain.ReadingSourceManual,
		Percent: 33,
	}
	_, err := client.UpdateReadingProgress(
		testhelper.WithCookie(ctx, accessToken.String()),
		setReq,
	)
	require.NoError(t, err)

	getReq := &booksv1.GetReadingStateRequest{
		BookId: book.ID.String(),
	}

	resp, err := client.GetReadingState(
		testhelper.WithCookie(ctx, accessToken.String()),
		getReq,
	)
	require.NoError(t, err)
	require.NotNil(t, resp.State)
	assert.Equal(t, domain.ReadingSourceManual, resp.State.Source)
	assert.Equal(t, int32(33), resp.State.Percent)
	assert.NotEmpty(t, resp.State.UpdatedAt)
}

func TestConnectGetReadingState_NotFound(t *testing.T) {
	book := addUniqueBook(t)
	client := newBooksTestClient(t)
	ctx := context.Background()

	req := &booksv1.GetReadingStateRequest{
		BookId: book.ID.String(),
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	// No state yet: an empty response, so the reader opens at the start.
	resp, err := client.GetReadingState(ctx, req)
	require.NoError(t, err)
	assert.Nil(t, resp.State)
}

func TestConnectGetReadingState_InvalidBookID(t *testing.T) {
	client := newBooksTestClient(t)
	ctx := context.Background()

	req := &booksv1.GetReadingStateRequest{
		BookId: "bad-uuid",
	}
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", accessToken.String())

	_, err := client.GetReadingState(ctx, req)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

// seedUserBook creates a user_book for userID with the given status.
func seedUserBook(t *testing.T, bookID uuid.UUID, status string) {
	t.Helper()
	require.NoError(t, testApp.TestSeeds().Repositories.Books.UpsertUserBook(
		context.Background(),
		domain.UserBook{ //nolint:exhaustruct //optional fields
			UserID:         userID,
			BookID:         bookID,
			Status:         status,
			Tags:           []string{},
			ShelfPositions: map[string]int{},
		},
	))
}

func getUserBookStatus(t *testing.T, bookID uuid.UUID) string {
	t.Helper()
	ub, err := testApp.TestSeeds().Repositories.Books.GetUserBook(
		context.Background(),
		userID,
		bookID,
	)
	require.NoError(t, err)
	return ub.Status
}

// seedUserBookProgress seeds a user_book with an explicit progress mode/page.
func seedUserBookProgress(
	t *testing.T, bookID uuid.UUID, status, progressMode string, currentPage int,
) {
	t.Helper()
	seedUserBook(t, bookID, status)
	require.NoError(t, testApp.TestSeeds().Repositories.Books.UpdateProgress(
		context.Background(), userID, bookID, progressMode, currentPage, 0,
	))
}

// TestUpdateReadingProgress_PromotesToReading_FromToRead checks promotion.
func TestUpdateReadingProgress_PromotesToReading_FromToRead(t *testing.T) {
	book := addUniqueBook(t)
	seedUserBook(t, book.ID, domain.StatusToRead)

	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceKobo, Percent: 10,
	})

	assert.Equal(t, domain.StatusReading, getUserBookStatus(t, book.ID))
}

// TestUpdateReadingProgress_UpdatesLibraryProgress: a push writes
// progress_percent and switches to percent mode, leaving current_page.
func TestUpdateReadingProgress_UpdatesLibraryProgress(t *testing.T) {
	book := addUniqueBook(t)
	seedUserBookProgress(t, book.ID, domain.StatusToRead, domain.ProgressModePages, 42)

	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceKobo, Percent: 40,
	})

	ub, err := testApp.TestSeeds().Repositories.Books.GetUserBook(
		context.Background(),
		userID,
		book.ID,
	)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusReading, ub.Status)
	assert.Equal(t, domain.ProgressModePercent, ub.ProgressMode)
	assert.Equal(t, 40, ub.ProgressPercent)
	assert.Equal(t, 42, ub.CurrentPage) // untouched — Kobo only reports percent
}

// TestUpdateReadingProgress_PromotesToReading_FromDropped checks revival.
func TestUpdateReadingProgress_PromotesToReading_FromDropped(t *testing.T) {
	book := addUniqueBook(t)
	seedUserBook(t, book.ID, domain.StatusDropped)

	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceKobo, Percent: 5,
	})

	assert.Equal(t, domain.StatusReading, getUserBookStatus(t, book.ID))
}

// TestUpdateReadingProgress_NoPromote_AlreadyReading checks no change.
func TestUpdateReadingProgress_NoPromote_AlreadyReading(t *testing.T) {
	book := addUniqueBook(t)
	seedUserBook(t, book.ID, domain.StatusReading)

	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 50,
	})

	assert.Equal(t, domain.StatusReading, getUserBookStatus(t, book.ID))
}

// TestUpdateReadingProgress_NoPromote_AlreadyRead checks no demotion.
func TestUpdateReadingProgress_NoPromote_AlreadyRead(t *testing.T) {
	book := addUniqueBook(t)
	seedUserBook(t, book.ID, domain.StatusRead)

	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 80,
	})

	ub, err := testApp.TestSeeds().Repositories.Books.GetUserBook(
		context.Background(),
		userID,
		book.ID,
	)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusRead, ub.Status) // not demoted
	assert.Equal(t, 100, ub.ProgressPercent)      // a read book stays at 100%

	state, err := testApp.TestSeeds().Services.Books.GetReadingState(
		context.Background(), userID, book.ID,
	)
	require.NoError(t, err)
	assert.Equal(t, 80, state.Percent) // resume position still recorded
}

// TestUpdateReadingProgress_NoPromote_ZeroPercent: Kobo sends 0 on open.
func TestUpdateReadingProgress_NoPromote_ZeroPercent(t *testing.T) {
	book := addUniqueBook(t)
	seedUserBook(t, book.ID, domain.StatusToRead)

	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceKobo, Percent: 0,
	})

	assert.Equal(t, domain.StatusToRead, getUserBookStatus(t, book.ID))
}
