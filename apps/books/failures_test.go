package books_test

import (
	"tools.xdoubleu.com/apps/books/internal/services/kobodevices"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/internal/domain"
	"tools.xdoubleu.com/apps/books/internal/repositories"
	"tools.xdoubleu.com/apps/books/kobo"
	"tools.xdoubleu.com/apps/books/pkg/books"
	"tools.xdoubleu.com/internal/kit/testhelper"
)

func TestSharedReadsOfTheLibrary(t *testing.T) {
	ctx := context.Background()
	for _, title := range []string{"Reading one", "Reading two"} {
		ub := addTestBook(t, title+uuid.NewString())
		ub.Status = domain.StatusReading
		require.NoError(t, testApp.TestSeeds().Services.Books.UpdateStatus(
			ctx, userID, *ub,
		))
	}

	reading, err := testApp.ListCurrentlyReading(ctx, userID, 2)
	require.NoError(t, err)
	assert.Len(t, reading, 2)
	_, err = testApp.ListBacklog(ctx, userID)
	require.NoError(t, err)

	now := time.Now()
	progress, err := testApp.BuildSharedProgress(ctx, userID, now, now)
	require.NoError(t, err)
	assert.Equal(t, now.Format(domain.ProgressDateFormat), progress.GetDateStart())
}

func TestDatabaseFailuresOfReadsAreReturned(t *testing.T) {
	ctx := context.Background()
	ub := addTestBook(t, "Scanned "+uuid.NewString())
	for calls := 0; calls < 2; calls++ {
		f := &testhelper.Fuse{Left: calls, Err: errors.New("injected"), Blown: false}
		repo := repositories.New(testhelper.FailingDB{DB: testDB, Fuse: f}).Books
		_, err := repo.GetUserBook(ctx, userID, ub.BookID)
		assert.Error(t, err, "database call %d", calls+1)
	}

	f := &testhelper.Fuse{Left: 0, Err: errors.New("injected"), Blown: false}
	devices := repositories.New(testhelper.FailingDB{DB: testDB, Fuse: f}).KoboDevices
	_, _, err := kobodevices.NewService(devices).RegisterKoboDevice(ctx, userID, "k", "s")
	assert.Error(t, err)
}

func TestParseCSVWithoutAShelfMeansToRead(t *testing.T) {
	entries, err := books.ParseCSV(strings.NewReader(
		"Book Id,Title,Author,Exclusive Shelf\n1,Emma,Jane Austen,\n",
	))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, domain.StatusToRead, entries[0].UserBook.Status)
}
