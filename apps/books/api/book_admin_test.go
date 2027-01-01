package books_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListCatalogBooks_ReturnsAllBooks(t *testing.T) {
	ub := addTestBook(t, "CatalogListTestBook")
	require.NotNil(t, ub)

	books, err := testApp.TestSeeds().Repositories.Books.ListCatalogBooks(
		context.Background(),
	)
	require.NoError(t, err)

	var found bool
	for _, b := range books {
		if b.ID == ub.BookID {
			found = true
			break
		}
	}
	assert.True(t, found, "newly added book must appear in ListCatalogBooks")
}

// TestGetBooksByIDs_ReturnsMatchingBooks: pgx has no encoder for []uuid.UUID,
// so IDs must be passed as strings and cast.
func TestGetBooksByIDs_ReturnsMatchingBooks(t *testing.T) {
	// ISBN-less books get distinct catalog entries.
	ub1 := addTestBookNoISBN(t, "GetBooksByIDs_Book1")
	ub2 := addTestBookNoISBN(t, "GetBooksByIDs_Book2")

	ctx := context.Background()

	books, err := testApp.TestSeeds().Repositories.Books.GetBooksByIDs(
		ctx,
		[]uuid.UUID{ub1.BookID, ub2.BookID},
	)
	require.NoError(t, err)

	ids := make([]uuid.UUID, len(books))
	for i, b := range books {
		ids[i] = b.ID
	}
	assert.ElementsMatch(
		t,
		[]uuid.UUID{ub1.BookID, ub2.BookID},
		ids,
		"GetBooksByIDs must return exactly the requested books",
	)

	none, err := testApp.TestSeeds().Repositories.Books.GetBooksByIDs(ctx, nil)
	require.NoError(t, err)
	assert.Nil(t, none)
}
