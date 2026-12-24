package books_test

import (
	"context"
	"math"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	booksv1 "tools.xdoubleu.com/gen/books/v1"
	"tools.xdoubleu.com/internal/kit/testhelper"
)

func f64(f float64) *float64 { return &f }

// addBookInSeries adds a full-metadata book (no Hardcover enrichment) in series.
func addBookInSeries(
	t *testing.T,
	title string,
	series string,
	position *float64,
) *domain.UserBook {
	t.Helper()
	ext := services.SourceProposal{ //nolint:exhaustruct // Index/Differs unused
		Source:         "manual",
		Title:          title,
		Authors:        []string{"Series Author"},
		ISBN13:         testISBN(title),
		CoverURL:       "https://example.com/cover.jpg",
		Description:    "Desc.",
		PageCount:      100,
		SeriesName:     series,
		SeriesPosition: position,
	}
	ub, err := testApp.TestSeeds().Services.Books.AddToLibrary(
		context.Background(), userID, ext, domain.StatusToRead, []string{},
	)
	require.NoError(t, err)
	return ub
}

func getBook(t *testing.T, bookID uuid.UUID) *domain.Book {
	t.Helper()
	book, err := testApp.TestSeeds().Repositories.Books.GetBookByID(
		context.Background(),
		bookID,
	)
	require.NoError(t, err)
	return book
}

func TestCreateBook_StoresSeries_FillOnly(t *testing.T) {
	uid := uuid.NewString()[:8]
	isbn := testISBN("create-series-" + uid)
	client := newBooksTestClient(t)

	create := func(series string, pos float64, total int32) {
		req := &booksv1.CreateBookRequest{
			Provider:       "hardcover",
			Title:          "Series Create " + uid,
			Author:         "Series Author",
			Isbn13:         isbn,
			CoverUrl:       "https://example.com/c.jpg",
			Description:    "Desc.",
			SeriesName:     "  " + series + " ",
			SeriesPosition: &pos,
			SeriesTotal:    total,
		}
		_, err := client.CreateBook(
			testhelper.WithCookie(context.Background(), accessToken.String()),
			req,
		)
		require.NoError(t, err)
	}

	create("Saga-"+uid, 3, 12)
	create("Other-"+uid, 9, 0)

	ub, err := testApp.TestSeeds().Repositories.Books.FindUserBookByISBN13(
		context.Background(), userID, isbn,
	)
	require.NoError(t, err)
	series := getBook(t, ub.BookID).Series
	require.NotNil(t, series)
	assert.Equal(t, "Saga-"+uid, series.Name, "an existing series is kept")
	assert.InDelta(t, 3.0, *series.Position, 0)
	require.NotNil(t, series.Total)
	assert.Equal(t, 12, *series.Total)
}

func TestCreateBook_DropsInvalidSeriesPosition(t *testing.T) {
	uid := uuid.NewString()[:8]
	isbn := testISBN("create-series-nan-" + uid)
	pos := math.NaN()
	req := &booksv1.CreateBookRequest{
		Provider:       "hardcover",
		Title:          "Series NaN " + uid,
		Author:         "Series Author",
		Isbn13:         isbn,
		CoverUrl:       "https://example.com/c.jpg",
		Description:    "Desc.",
		SeriesName:     "Saga-" + uid,
		SeriesPosition: &pos,
	}
	_, err := newBooksTestClient(
		t,
	).CreateBook(testhelper.WithCookie(context.Background(), accessToken.String()), req)
	require.NoError(t, err)

	ub, err := testApp.TestSeeds().Repositories.Books.FindUserBookByISBN13(
		context.Background(), userID, isbn,
	)
	require.NoError(t, err)
	series := getBook(t, ub.BookID).Series
	require.NotNil(t, series)
	assert.Nil(t, series.Position)
	assert.Nil(t, series.Total, "a zero total is unknown")
}

func TestGetSeries_MergesLibraryAndHardcover(t *testing.T) {
	uid := uuid.NewString()[:8]
	name := "Merge Saga " + uid
	owned := addBookInSeries(t, "Second Volume "+uid, name, f64(2))

	req := &booksv1.GetSeriesRequest{Name: name}
	resp, err := newBooksTestClient(
		t,
	).GetSeries(testhelper.WithCookie(context.Background(), accessToken.String()), req)
	require.NoError(t, err)

	msg := resp
	assert.Equal(t, name, msg.Name)
	assert.Equal(t, int32(2), msg.Total)
	assert.False(t, msg.ExternalUnavailable)
	require.Len(t, msg.Entries, 2)

	missing := msg.Entries[0]
	require.NotNil(t, missing.External, "the mock's volume 1 isn't owned")
	assert.Nil(t, missing.UserBook)
	assert.InDelta(t, 1.0, missing.GetPosition(), 0)
	assert.Equal(t, name, missing.External.SeriesName)

	have := msg.Entries[1]
	require.NotNil(t, have.UserBook)
	assert.Equal(t, owned.BookID.String(), have.UserBook.BookId)
	assert.Equal(t, name, have.UserBook.Book.SeriesName)

	total := getBook(t, owned.BookID).Series.Total
	require.NotNil(t, total)
	assert.Equal(t, 2, *total, "Hardcover's count is cached on the book")
}

func TestGetSeries_EmptyName_InvalidArgument(t *testing.T) {
	req := &booksv1.GetSeriesRequest{Name: "  "}
	_, err := newBooksTestClient(
		t,
	).GetSeries(testhelper.WithCookie(context.Background(), accessToken.String()), req)
	var connErr *connect.Error
	require.ErrorAs(t, err, &connErr)
	assert.Equal(t, connect.CodeInvalidArgument, connErr.Code())
}

func TestUpdateBook_SetsAndClearsSeries(t *testing.T) {
	uid := uuid.NewString()[:8]
	ub := addBookInSeries(t, "Edit Series "+uid, "Edit Saga "+uid, f64(1))
	require.NoError(t, testApp.TestSeeds().Repositories.Books.SetSeriesTotals(
		context.Background(), map[string]int{"Edit Saga " + uid: 7},
	))
	client := newAdminBooksTestClient(t)

	update := func(series string, pos *float64) *booksv1.Book {
		req := &booksv1.UpdateBookRequest{
			BookId: ub.BookID.String(),
			Metadata: &booksv1.Book{
				Title:          "Edit Series " + uid,
				Authors:        []string{"Series Author"},
				SeriesName:     series,
				SeriesPosition: pos,
			},
		}
		resp, err := client.UpdateBook(
			testhelper.WithCookie(context.Background(), accessToken.String()),
			req,
		)
		require.NoError(t, err)
		return resp.Book
	}

	got := update("Edit Saga "+uid, f64(1.5))
	assert.Equal(t, "Edit Saga "+uid, got.SeriesName)
	assert.InDelta(t, 1.5, got.GetSeriesPosition(), 0)
	assert.Equal(t, int32(7), got.SeriesTotal, "same series keeps its total")

	got = update("Renamed "+uid, nil)
	assert.Equal(t, "Renamed "+uid, got.SeriesName)
	assert.Nil(t, got.SeriesPosition)
	assert.Zero(t, got.SeriesTotal)

	got = update("", nil)
	assert.Empty(t, got.SeriesName)
	assert.Nil(t, getBook(t, ub.BookID).Series)
}

func TestUpdateBook_SetsAndClearsCoveredRange(t *testing.T) {
	uid := uuid.NewString()[:8]
	ub := addBookInSeries(t, "Omnibus "+uid, "Omni Saga "+uid, f64(1))
	client := newAdminBooksTestClient(t)

	update := func(end *float64) *booksv1.Book {
		resp, err := client.UpdateBook(
			testhelper.WithCookie(context.Background(), accessToken.String()),
			&booksv1.UpdateBookRequest{
				BookId: ub.BookID.String(),
				Metadata: &booksv1.Book{
					Title:             "Omnibus " + uid,
					Authors:           []string{"Series Author"},
					SeriesName:        "Omni Saga " + uid,
					SeriesPosition:    f64(1),
					SeriesPositionEnd: end,
				},
			},
		)
		require.NoError(t, err)
		return resp.Book
	}

	got := update(f64(5))
	assert.InDelta(t, 5.0, got.GetSeriesPositionEnd(), 0)
	stored := getBook(t, ub.BookID).Series
	require.NotNil(t, stored)
	require.NotNil(t, stored.PositionEnd)
	assert.InDelta(t, 5.0, *stored.PositionEnd, 0)

	got = update(nil)
	assert.Nil(t, got.SeriesPositionEnd)
	assert.Nil(t, getBook(t, ub.BookID).Series.PositionEnd)
}

func TestMergeBooks_KeepsLoserSeries(t *testing.T) {
	uid := uuid.NewString()[:8]
	winner := addTestBookNoISBN(t, "Merge Winner "+uid)
	loser := addBookInSeries(t, "Merge Loser "+uid, "Loser Saga "+uid, f64(4))

	_, _, err := testApp.TestSeeds().Services.Books.MergeBooks(
		context.Background(), userID, winner.BookID,
		[]uuid.UUID{loser.BookID}, nil, nil, nil,
	)
	require.NoError(t, err)

	series := getBook(t, winner.BookID).Series
	require.NotNil(t, series)
	assert.Equal(t, "Loser Saga "+uid, series.Name)
	assert.InDelta(t, 4.0, *series.Position, 0)
}

func TestMergeBooks_WinnerKeepsOwnSeries(t *testing.T) {
	uid := uuid.NewString()[:8]
	winner := addBookInSeries(t, "Own Winner "+uid, "Winner Saga "+uid, f64(1))
	loser := addBookInSeries(t, "Own Loser "+uid, "Loser Saga "+uid, f64(2))

	_, _, err := testApp.TestSeeds().Services.Books.MergeBooks(
		context.Background(), userID, winner.BookID,
		[]uuid.UUID{loser.BookID}, nil, nil, nil,
	)
	require.NoError(t, err)
	assert.Equal(t, "Winner Saga "+uid, getBook(t, winner.BookID).Series.Name)
}

func TestMergeBooks_ResolvedMetadataKeepsSeries(t *testing.T) {
	uid := uuid.NewString()[:8]
	winner := addBookInSeries(t, "Resolved Winner "+uid, "Winner Saga "+uid, f64(1))
	loser := addTestBookNoISBN(t, "Resolved Loser "+uid)

	_, _, err := testApp.TestSeeds().Services.Books.MergeBooks(
		context.Background(), userID, winner.BookID,
		[]uuid.UUID{loser.BookID},
		&domain.Book{ //nolint:exhaustruct // partial
			Title: "Resolved " + uid, Authors: []string{"Series Author"},
		},
		nil, nil,
	)
	require.NoError(t, err)

	book := getBook(t, winner.BookID)
	assert.Equal(t, "Resolved "+uid, book.Title)
	require.NotNil(t, book.Series)
	assert.Equal(t, "Winner Saga "+uid, book.Series.Name)
}

func TestSeriesBackfill_ListsOnlyUncheckedWithoutSeries(t *testing.T) {
	ctx := context.Background()
	repo := testApp.TestSeeds().Repositories.Books
	plain := addBookInSeries(t, "Backfill plain "+uuid.NewString(), "", nil)
	checked := addBookInSeries(t, "Backfill checked "+uuid.NewString(), "", nil)
	inSeries := addBookInSeries(
		t, "Backfill series "+uuid.NewString(), "Some Series", f64(1),
	)

	require.NoError(t, repo.ApplySeriesBackfill(ctx, nil, []uuid.UUID{checked.BookID}))

	books, err := repo.ListBooksForSeriesBackfill(ctx, 10000)
	require.NoError(t, err)
	ids := map[uuid.UUID]bool{}
	for _, b := range books {
		ids[b.ID] = true
		require.NotNil(t, b.ISBN13)
	}
	assert.True(t, ids[plain.BookID])
	assert.False(t, ids[checked.BookID])
	assert.False(t, ids[inSeries.BookID])
}

func TestListUserBooksInSeriesNames_GroupsBySeries(t *testing.T) {
	uid := uuid.NewString()[:8]
	a := addBookInSeries(t, "Batch A "+uid, "Batch One "+uid, f64(2))
	b := addBookInSeries(t, "Batch B "+uid, "Batch One "+uid, f64(1))
	c := addBookInSeries(t, "Batch C "+uid, "Batch Two "+uid, f64(1))
	repo := testApp.TestSeeds().Repositories.Books

	got, err := repo.ListUserBooksInSeriesNames(context.Background(), userID,
		[]string{"Batch One " + uid, "Batch Two " + uid, "Missing " + uid})
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Len(t, got["Batch One "+uid], 2)
	assert.Equal(t, b.BookID, got["Batch One "+uid][0].Book.ID, "by position")
	assert.Equal(t, a.BookID, got["Batch One "+uid][1].Book.ID)
	assert.Equal(t, c.BookID, got["Batch Two "+uid][0].Book.ID)
}

func TestSetSeriesTotals_WritesEverySeries(t *testing.T) {
	uid := uuid.NewString()[:8]
	a := addBookInSeries(t, "Tot A "+uid, "Tot One "+uid, f64(1))
	b := addBookInSeries(t, "Tot B "+uid, "Tot Two "+uid, f64(1))
	repo := testApp.TestSeeds().Repositories.Books

	require.NoError(t, repo.SetSeriesTotals(context.Background(),
		map[string]int{"Tot One " + uid: 4, "Tot Two " + uid: 9}))
	require.NoError(t, repo.SetSeriesTotals(context.Background(), nil))

	assert.Equal(t, 4, *getBook(t, a.BookID).Series.Total)
	assert.Equal(t, 9, *getBook(t, b.BookID).Series.Total)
}

func TestApplySeriesBackfill_SetsSeriesAndMarksChecked(t *testing.T) {
	uid := uuid.NewString()[:8]
	a := addBookInSeries(t, "Fill A "+uid, "Fill Old "+uid, f64(1))
	b := addBookInSeries(t, "Fill B "+uid, "Fill Old B "+uid, f64(1))
	repo := testApp.TestSeeds().Repositories.Books
	total := 5

	require.NoError(t, repo.ApplySeriesBackfill(context.Background(),
		map[uuid.UUID]*domain.BookSeries{
			a.BookID: {Name: "Filled " + uid, Position: f64(3), Total: &total},
		},
		[]uuid.UUID{a.BookID, b.BookID}))
	require.NoError(t, repo.ApplySeriesBackfill(context.Background(), nil, nil))

	got := getBook(t, a.BookID).Series
	assert.Equal(t, "Filled "+uid, got.Name)
	assert.InDelta(t, 3.0, *got.Position, 0)
	assert.Equal(t, 5, *got.Total)
	assert.Equal(t, "Fill Old B "+uid, getBook(t, b.BookID).Series.Name)
}
