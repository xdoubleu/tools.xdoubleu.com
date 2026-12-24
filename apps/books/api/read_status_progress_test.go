package books_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
)

func addTestBookWithPages(t *testing.T, title string, pages int) *domain.UserBook {
	t.Helper()
	ext := services.SourceProposal{ //nolint:exhaustruct //optional fields not needed
		Source:    "manual",
		Title:     title,
		Authors:   []string{"Test Author"},
		ISBN13:    testISBN(title),
		PageCount: pages,
	}
	ub, err := testApp.TestSeeds().Services.Books.AddToLibrary(
		context.Background(), userID, ext, domain.StatusToRead, []string{},
	)
	require.NoError(t, err)
	return ub
}

func setStatus(t *testing.T, ub *domain.UserBook, status string) *domain.UserBook {
	t.Helper()
	ctx := context.Background()
	ub.Status = status
	require.NoError(
		t,
		testApp.TestSeeds().Services.Books.UpdateStatus(ctx, userID, *ub),
	)
	saved, err := testApp.TestSeeds().Repositories.Books.GetUserBook(
		ctx,
		userID,
		ub.BookID,
	)
	require.NoError(t, err)
	return saved
}

func TestReadStatus_PagesModeMovesToLastPage(t *testing.T) {
	ub := addTestBookWithPages(t, "ReadStatus Pages", 320)

	saved := setStatus(t, ub, domain.StatusRead)

	assert.Equal(t, domain.ProgressModePages, saved.ProgressMode)
	assert.Equal(t, 320, saved.CurrentPage)
	assert.Equal(t, 100, saved.ProgressPercent)
	assert.Equal(t, 100, saved.DisplayProgressPercent())
}

func TestReadStatus_UnknownPageCountSwitchesToPercent(t *testing.T) {
	ub := addTestBookNoISBN(t, "ReadStatus No Pages")

	saved := setStatus(t, ub, domain.StatusRead)

	assert.Equal(t, domain.ProgressModePercent, saved.ProgressMode)
	assert.Equal(t, 100, saved.DisplayProgressPercent())
}

func TestReadStatus_ProgressEditStaysFull(t *testing.T) {
	ctx := context.Background()
	ub := addTestBookWithPages(t, "ReadStatus Progress Edit", 200)
	setStatus(t, ub, domain.StatusRead)

	require.NoError(t, testApp.TestSeeds().Services.Books.UpdateProgress(
		ctx, userID, ub.BookID, domain.ProgressModePercent, 0, 40,
	))

	saved, err := testApp.TestSeeds().Repositories.Books.GetUserBook(
		ctx,
		userID,
		ub.BookID,
	)
	require.NoError(t, err)
	assert.Equal(t, 100, saved.DisplayProgressPercent())
}

func TestReadStatus_LeavingReadStartsNewRead(t *testing.T) {
	ub := addTestBookWithPages(t, "ReadStatus Reread", 150)
	read := setStatus(t, ub, domain.StatusRead)

	saved := setStatus(t, read, domain.StatusReading)

	assert.Equal(t, 0, saved.CurrentPage)
	assert.Equal(t, 0, saved.ProgressPercent)
	assert.Equal(t, 0, saved.DisplayProgressPercent())
}

func TestReadStatus_AddedAsReadIsFull(t *testing.T) {
	ext := services.SourceProposal{ //nolint:exhaustruct //optional fields not needed
		Source:  "manual",
		Title:   "ReadStatus Added Read",
		Authors: []string{"Test Author"},
		ISBN13:  testISBN("ReadStatus Added Read"),
	}
	ub, err := testApp.TestSeeds().Services.Books.AddToLibrary(
		context.Background(), userID, ext, domain.StatusRead, []string{},
	)
	require.NoError(t, err)

	assert.Equal(t, 100, ub.DisplayProgressPercent())
}
