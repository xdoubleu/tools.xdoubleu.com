package books_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/common/api/kit/database"
)

func TestBooksRepo_UpsertAndGetBySourceURL(t *testing.T) {
	ctx := context.Background()
	sourceURL := "https://example.test/article/" + uuid.NewString()
	pageCount := 12
	book, err := testApp.TestSeeds().Repositories.Books.UpsertBookBySourceURL(
		ctx,
		domain.Book{ //nolint:exhaustruct //only fields under test
			Title:     "Sourced " + uuid.NewString(),
			Authors:   []string{"Test Author"},
			PageCount: &pageCount,
			SourceURL: &sourceURL,
		},
	)
	require.NoError(t, err)

	got, err := testApp.TestSeeds().Repositories.Books.GetBookBySourceURL(
		ctx, sourceURL,
	)
	require.NoError(t, err)
	assert.Equal(t, book.ID, got.ID)
	assert.Equal(t, book.Title, got.Title)
	assert.Equal(t, &pageCount, got.PageCount)
}

func TestBooksRepo_GetBySourceURL_NotFound(t *testing.T) {
	_, err := testApp.TestSeeds().Repositories.Books.GetBookBySourceURL(
		context.Background(), "https://example.test/missing/"+uuid.NewString(),
	)
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
}

func TestBooksRepo_SourceURLErrorsReturned(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	sourceURL := "https://example.test/cancelled/" + uuid.NewString()
	_, err := testApp.TestSeeds().Repositories.Books.UpsertBookBySourceURL(
		ctx,
		domain.Book{ //nolint:exhaustruct //only fields under test
			Title: "Cancelled", SourceURL: &sourceURL,
		},
	)
	require.Error(t, err)
	assert.NotErrorIs(t, err, database.ErrResourceNotFound)

	_, err = testApp.TestSeeds().Repositories.Books.GetBookBySourceURL(
		ctx, sourceURL,
	)
	require.Error(t, err)
	assert.NotErrorIs(t, err, database.ErrResourceNotFound)
}
