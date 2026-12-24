package books_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	books "tools.xdoubleu.com/apps/books/api"
	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
)

func learnProposal(title string) services.SourceProposal {
	//nolint:exhaustruct //optional fields not needed
	return services.SourceProposal{
		Source:  "manual",
		Title:   title,
		Authors: []string{"Test Author"},
		ISBN13:  testISBN(title),
	}
}

func TestAddToLibraryIfAbsent_AddsToShelf(t *testing.T) {
	ub, err := testApp.TestSeeds().Services.Books.AddToLibraryIfAbsent(
		context.Background(), userID, learnProposal("IfAbsent New"), "To Learn",
	)
	require.NoError(t, err)
	assert.Equal(t, "To Learn", ub.Status)
}

func TestAddToLibraryIfAbsent_OwnedBookKeepsShelf(t *testing.T) {
	ctx := context.Background()
	owned, err := testApp.TestSeeds().Services.Books.AddToLibrary(
		ctx, userID, learnProposal("IfAbsent Owned"), domain.StatusReading, []string{},
	)
	require.NoError(t, err)

	ub, err := testApp.TestSeeds().Services.Books.AddToLibraryIfAbsent(
		ctx, userID, learnProposal("IfAbsent Owned"), "To Learn",
	)
	require.NoError(t, err)
	assert.Equal(t, owned.BookID, ub.BookID)
	assert.Equal(t, domain.StatusReading, ub.Status)
}

// The Hardcover mock resolves every ISBN to one fixed book other tests may
// already own, so this asserts resolution and idempotence, not the shelf.
func TestEnsureLibraryBook_ResolvesIntoLibrary(t *testing.T) {
	ctx := context.Background()

	bookID, err := testApp.EnsureLibraryBook(
		ctx,
		userID,
		"hardcover",
		"978",
		"To Learn",
	)
	require.NoError(t, err)
	first, err := testApp.TestSeeds().Services.Books.GetUserBook(ctx, userID, bookID)
	require.NoError(t, err)

	againID, err := testApp.EnsureLibraryBook(ctx, userID, "hardcover", "978", "Other")
	require.NoError(t, err)
	again, err := testApp.TestSeeds().Services.Books.GetUserBook(ctx, userID, againID)
	require.NoError(t, err)
	assert.Equal(t, bookID, againID)
	assert.Equal(t, first.Status, again.Status)
}

func TestEnsureLibraryBook_UnknownProviderNotFound(t *testing.T) {
	_, err := testApp.EnsureLibraryBook(
		context.Background(), userID, "no-such-provider", "123", "To Learn",
	)
	assert.ErrorIs(t, err, books.ErrExternalBookNotFound)
}

func TestGetLibraryBookByID_ReadBookReportsFullProgress(t *testing.T) {
	ub := addTestBookWithPages(t, "GetLibraryBookByID Read", 90)
	setStatus(t, ub, domain.StatusRead)

	result, err := testApp.GetLibraryBookByID(context.Background(), userID, ub.BookID)
	require.NoError(t, err)
	assert.Equal(t, 100, result.ProgressPercent)
}
