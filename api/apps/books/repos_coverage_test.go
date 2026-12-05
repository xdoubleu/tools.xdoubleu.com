package books_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFindBookByTitleAndAuthor_NotFound exercises the repository method when no
// matching book exists — covers the 0-coverage path.
func TestFindBookByTitleAndAuthor_NotFound(t *testing.T) {
	book, err := testApp.TestSeeds().Repositories.Books.FindBookByTitleAndAuthor(
		context.Background(),
		"nonexistent-title-xyz",
		"nonexistent-author-xyz",
	)
	require.Error(t, err)
	assert.Nil(t, book)
}

// TestFindBookByTitleAndAuthor_Found adds a book and then looks it up by title/author.
func TestFindBookByTitleAndAuthor_Found(t *testing.T) {
	ub := addTestBook(t, "FindByTitleBook")
	require.NotNil(t, ub)

	book, err := testApp.TestSeeds().Repositories.Books.FindBookByTitleAndAuthor(
		context.Background(),
		"FindByTitleBook",
		"Test Author",
	)
	require.NoError(t, err)
	assert.NotNil(t, book)
	assert.Equal(t, "FindByTitleBook", book.Title)
}

func TestSetBookTitle(t *testing.T) {
	ub := addTestBook(t, "SetTitleBook")
	require.NoError(t, testApp.TestSeeds().Repositories.Books.SetBookTitle(
		context.Background(), ub.BookID, "SetTitleBook Renamed",
	))
	assert.Equal(t, "SetTitleBook Renamed", getBook(t, ub.BookID).Title)
}

// TestAddToLibrary_SplitsSeriesTitleSuffix covers a Goodreads-style title: the
// suffix leaves the stored title and becomes the series.
func TestAddToLibrary_SplitsSeriesTitleSuffix(t *testing.T) {
	ub := addTestBook(t, "Suffix Book (Suffix Saga, #2)")
	book := getBook(t, ub.BookID)
	assert.Equal(t, "Suffix Book", book.Title)
	require.NotNil(t, book.Series)
	assert.Equal(t, "Suffix Saga", book.Series.Name)
	assert.InDelta(t, 2.0, *book.Series.Position, 0)
}
