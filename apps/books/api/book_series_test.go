package books_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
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
