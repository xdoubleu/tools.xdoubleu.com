package books_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
)

func TestWikidataSeries_StoredBesideHardcover(t *testing.T) {
	ctx := context.Background()
	repo := testApp.TestSeeds().Repositories.Books
	ub := addBookInSeries(
		t, "Wikidata Series Book "+uuid.NewString(), "Hardcover Series", f64(2),
	)

	stale, err := repo.ListBooksForWikidataSeries(
		ctx,
		time.Now().Add(-time.Hour),
		100000,
	)
	require.NoError(t, err)
	assert.Contains(t, bookIDs(stale), ub.BookID.String(), "never checked")

	require.NoError(t, repo.SetWikidataSeries(ctx, ub.BookID,
		&domain.BookSeries{
			Name: "Wikidata Name", Position: f64(3), PositionEnd: nil, Total: nil,
		}))

	stale, err = repo.ListBooksForWikidataSeries(
		ctx,
		time.Now().Add(-time.Hour),
		100000,
	)
	require.NoError(t, err)
	assert.NotContains(t, bookIDs(stale), ub.BookID.String(), "freshly checked")
	stale, err = repo.ListBooksForWikidataSeries(ctx, time.Now().Add(time.Hour), 100000)
	require.NoError(t, err)
	assert.Contains(t, bookIDs(stale), ub.BookID.String(), "checked before the cutoff")

	rows, err := repo.ListSeriesSources(ctx, userID)
	require.NoError(t, err)
	var got *domain.SeriesSources
	for i := range rows {
		if rows[i].BookID == ub.BookID {
			got = &rows[i]
		}
	}
	require.NotNil(t, got)
	assert.Equal(t, "Hardcover Series", *got.HardcoverName)
	assert.Equal(t, "Wikidata Name", *got.WikidataName)
	assert.InDelta(t, 3.0, *got.WikidataPosition, 0)
	assert.NotNil(t, got.WikidataCheckedAt)

	require.NoError(t, repo.SetWikidataSeries(ctx, ub.BookID, nil))
	assert.Equal(t, "Hardcover Series", getBook(t, ub.BookID).Series.Name)
}

func bookIDs(books []domain.Book) []string {
	ids := make([]string, 0, len(books))
	for _, b := range books {
		ids = append(ids, b.ID.String())
	}
	return ids
}
