//nolint:exhaustruct // sparse fixtures
package books_test

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/epubtest"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/apps/books/api/internal/services/positions"
	"tools.xdoubleu.com/common/api/kit/database"
)

// setupPhysicalBook adds epubtest.PhysicalEPUB to owner's library, tagged
// own-physical when physical.
func setupPhysicalBook(
	t *testing.T, owner string, printPages, physical bool,
) uuid.UUID {
	t.Helper()
	title := "Physical-" + uuid.NewString()
	seedBookInLibrary(t, owner, title, "Author", "")
	result, err := uploadViaTestApp(t, owner, "physical.epub",
		epubtest.PhysicalEPUB(title, printPages))
	require.NoError(t, err)
	bookID := result.UserBook.BookID
	if physical {
		require.NoError(t, testApp.TestSeeds().Services.Books.ToggleTag(
			context.Background(), owner, bookID, domain.TagOwnPhysical,
		))
	}
	return bookID
}

func savePage(t *testing.T, bookID uuid.UUID, page int32, readAt time.Time) {
	t.Helper()
	err := testApp.TestSeeds().Services.Library.UpdateProgress(
		context.Background(), userID, bookID,
		services.ProgressUpdate{
			Mode: domain.ProgressModePages, Page: int(page), Percent: 0,
			ReadAt: readAt,
		},
	)
	require.NoError(t, err)
}

func TestPhysical_PageSaveWritesPhysicalReadingState(t *testing.T) {
	bookID := setupPhysicalBook(t, userID, true, true)
	readAt := time.Now().Add(-time.Minute).UTC().Truncate(time.Second)

	savePage(t, bookID, 3, readAt)

	state := readState(t, bookID)
	assert.Equal(t, domain.ReadingSourcePhysical, state.Source)
	assert.Equal(t, epubPos(epubtest.PhysicalCh2Href, 0), state.Position)
	require.NotNil(t, state.ReadAt)
	assert.WithinDuration(t, readAt, *state.ReadAt, time.Second)

	view, err := testApp.TestSeeds().Services.Library.ReadingState(
		context.Background(), userID, bookID,
	)
	require.NoError(t, err)
	require.NotNil(t, view)
	assert.Equal(t, 3, view.PhysicalPage)
	assert.Equal(t, "Epigraph. Two Chapter 2 sentence 01 is right here.",
		view.PhysicalExcerpt, "blocks are spaced apart")

	// An older page entry (an offline replay) loses to the newer one.
	savePage(t, bookID, 5, readAt.Add(-time.Hour))
	assert.Equal(t, epubPos(epubtest.PhysicalCh2Href, 0), readState(t, bookID).Position)
}

func TestPhysical_UnchangedPageKeepsTheNewerDigitalPosition(t *testing.T) {
	bookID := setupPhysicalBook(t, userID, true, true)
	savePage(t, bookID, 3, time.Now().Add(-time.Hour))
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: bookID, Source: domain.ReadingSourceWeb, Percent: 40,
		ReadAt: at(1), Position: epubPos(epubtest.PhysicalCh2Href, 5),
	})

	savePage(t, bookID, 3, time.Now())

	state := readState(t, bookID)
	assert.Equal(t, domain.ReadingSourceWeb, state.Source)
	assert.Equal(t, epubPos(epubtest.PhysicalCh2Href, 5), state.Position)
}

func TestPhysical_UnchangedPageSyncsWhenNoPhysicalStateYet(t *testing.T) {
	bookID := setupPhysicalBook(t, userID, true, true)
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: bookID, Source: domain.ReadingSourceWeb, Percent: 5,
		ReadAt: at(10), Position: epubPos(epubtest.PhysicalCh1Href, 0),
	})
	books := testApp.TestSeeds().Services.Books
	require.Eventually(t, func() bool {
		ub, err := books.GetUserBook(context.Background(), userID, bookID)
		return err == nil && ub.CurrentPage > 0
	}, 5*time.Second, 20*time.Millisecond)
	require.NoError(t, testApp.TestSeeds().Repositories.Books.UpdateProgress(
		context.Background(), userID, bookID, domain.ProgressModePages, 3, 0,
	))

	savePage(t, bookID, 3, time.Now())

	state := readState(t, bookID)
	assert.Equal(t, domain.ReadingSourcePhysical, state.Source)
	assert.Equal(t, epubPos(epubtest.PhysicalCh2Href, 0), state.Position)

	// Saving again changes nothing once a newer digital read lands.
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: bookID, Source: domain.ReadingSourceWeb, Percent: 40,
		ReadAt: at(0), Position: epubPos(epubtest.PhysicalCh2Href, 5),
	})
	savePage(t, bookID, 3, time.Now())
	assert.Equal(t, domain.ReadingSourceWeb, readState(t, bookID).Source)
}

func TestPhysical_UnchangedPageSyncsWithoutAnyReadingState(t *testing.T) {
	bookID := setupPhysicalBook(t, userID, true, true)
	require.NoError(t, testApp.TestSeeds().Repositories.Books.UpdateProgress(
		context.Background(), userID, bookID, domain.ProgressModePages, 3, 0,
	))

	savePage(t, bookID, 3, time.Now())

	state := readState(t, bookID)
	assert.Equal(t, domain.ReadingSourcePhysical, state.Source)
	assert.Equal(t, epubPos(epubtest.PhysicalCh2Href, 0), state.Position)
}

func TestPhysical_UnchangedPageAlreadySyncedIsNotWrittenAgain(t *testing.T) {
	bookID := setupPhysicalBook(t, userID, true, true)
	first := time.Now().Add(-time.Hour).UTC()
	savePage(t, bookID, 3, first)

	savePage(t, bookID, 3, time.Now())

	state := readState(t, bookID)
	assert.Equal(t, domain.ReadingSourcePhysical, state.Source)
	require.NotNil(t, state.ReadAt)
	assert.WithinDuration(t, first, *state.ReadAt, time.Second)
}

func TestPhysical_UnchangedPageSyncsWhenDigitalReadIsBeforeIt(t *testing.T) {
	bookID := setupPhysicalBook(t, userID, true, true)
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: bookID, Source: domain.ReadingSourceWeb, Percent: 1,
		ReadAt: at(1), Position: epubPos(epubtest.PhysicalCh1Href, 0),
	})
	require.NoError(t, testApp.TestSeeds().Repositories.Books.UpdateProgress(
		context.Background(), userID, bookID, domain.ProgressModePages, 3, 0,
	))

	savePage(t, bookID, 3, time.Now())

	assert.Equal(t, domain.ReadingSourcePhysical, readState(t, bookID).Source)
}

func TestPhysical_PageSaveWithoutPhysicalCopyWritesNoState(t *testing.T) {
	bookID := setupPhysicalBook(t, userID, true, false)

	savePage(t, bookID, 3, time.Now())

	_, err := testApp.TestSeeds().Services.Books.GetReadingState(
		context.Background(), userID, bookID,
	)
	require.ErrorIs(t, err, database.ErrResourceNotFound)
}

func TestPhysical_DigitalPositionFollowsCurrentPage(t *testing.T) {
	bookID := setupPhysicalBook(t, userID, true, true)
	half := len("Epigraph.Two") +
		len(epubtest.PhysicalSentence(2, 1))*epubtest.PhysicalSentences/2

	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: bookID, Source: domain.ReadingSourceWeb, Percent: 60,
		ReadAt: at(1), Position: epubPos(epubtest.PhysicalCh2Href, half),
	})

	require.Eventually(t, func() bool {
		ub, err := testApp.TestSeeds().Services.Books.GetUserBook(
			context.Background(),
			userID,
			bookID,
		)
		return err == nil && ub.CurrentPage == 4
	}, 5*time.Second, 20*time.Millisecond)

	_, page := testApp.TestSeeds().Services.Library.TranslatePosition(
		context.Background(), userID, bookID,
		domain.ReadingPosition{Href: epubtest.PhysicalCh3Href, Offset: 0},
	)
	assert.Equal(t, 5, page)
}

func TestPhysical_SetCurrentPageOnlyForTheLatestDigitalState(t *testing.T) {
	ctx := context.Background()
	bookID := setupPhysicalBook(t, userID, false, true)
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: bookID, Source: domain.ReadingSourceWeb, Percent: 10, ReadAt: at(1),
	})
	state := readState(t, bookID)
	books := testApp.TestSeeds().Repositories.Books

	require.NoError(t, books.SetCurrentPageIfLatest(
		ctx, userID, bookID, 77, state.UpdatedAt.Add(-time.Second),
	))
	ub, err := testApp.TestSeeds().Services.Books.GetUserBook(ctx, userID, bookID)
	require.NoError(t, err)
	assert.NotEqual(t, 77, ub.CurrentPage, "a stale digital write")

	require.NoError(
		t,
		books.SetCurrentPageIfLatest(ctx, userID, bookID, 77, state.UpdatedAt),
	)
	ub, err = testApp.TestSeeds().Services.Books.GetUserBook(ctx, userID, bookID)
	require.NoError(t, err)
	assert.Equal(t, 77, ub.CurrentPage)
}

func TestPhysical_CopyDetailsRoundTrip(t *testing.T) {
	ctx := context.Background()
	bookID := setupPhysicalBook(t, userID, false, true)
	physical := testApp.TestSeeds().Services.Physical

	got, err := physical.Copy(ctx, userID, bookID)
	require.NoError(t, err)
	assert.True(t, got.Syncable)
	assert.False(t, got.HasPrintPages)
	assert.Equal(t, 1, got.Copy.TextStartPage)
	require.Len(t, got.Chapters, 3)
	chapterTwo := got.Chapters[1]
	assert.Equal(t, "Chapter Two", chapterTwo.Title)

	err = physical.UpdateCopy(ctx, userID, bookID, domain.PhysicalCopy{
		PageCount:     320,
		TextStartPage: 9,
		Anchors: []domain.PhysicalAnchor{
			{Page: 87, Href: chapterTwo.Position.Href,
				Offset: chapterTwo.Position.Offset},
		},
		Syncable: false,
	})
	require.NoError(t, err)

	got, err = physical.Copy(ctx, userID, bookID)
	require.NoError(t, err)
	assert.Equal(t, 320, got.Copy.PageCount)
	assert.Equal(t, 9, got.Copy.TextStartPage)
	require.Len(t, got.Copy.Anchors, 1)
	assert.Equal(t, 87, got.Copy.Anchors[0].Page)
	assert.Equal(t, chapterTwo.Position.Href, got.Copy.Anchors[0].Href)

	ub, err := testApp.TestSeeds().Services.Books.GetUserBook(ctx, userID, bookID)
	require.NoError(t, err)
	require.NotNil(t, ub.PhysicalPageCount)
	assert.Equal(t, 320, *ub.PhysicalPageCount)

	savePage(t, bookID, 87, time.Now())
	assert.Equal(t, epubPos(chapterTwo.Position.Href,
		chapterTwo.Position.Offset), readState(t, bookID).Position,
		"the anchor pins page 87")
}

func TestPhysical_CopyErrors(t *testing.T) {
	ctx := context.Background()
	bookID := setupPhysicalBook(t, userID, false, true)
	physical := testApp.TestSeeds().Services.Physical

	err := physical.UpdateCopy(ctx, userID, bookID, domain.PhysicalCopy{
		PageCount: -3, TextStartPage: 0, Anchors: nil, Syncable: false,
	})
	assert.ErrorIs(t, err, positions.ErrInvalidPhysicalCopy)

	err = physical.UpdateCopy(ctx, userID, uuid.New(), domain.PhysicalCopy{
		PageCount: 3, TextStartPage: 0, Anchors: nil, Syncable: false,
	})
	assert.Error(t, err)

	_, err = physical.Copy(ctx, userID, uuid.New())
	assert.ErrorIs(t, err, database.ErrResourceNotFound)

	_, err = physical.Copy(ctx, userID, uuid.Nil)
	assert.Error(t, err)
}

func TestPhysical_KoboFollowsPageEntry(t *testing.T) {
	ts := httptest.NewServer(getRoutes())
	t.Cleanup(ts.Close)
	ctx := context.Background()
	owner := "physical-kobo-" + uuid.NewString()
	bookID := setupPhysicalBook(t, owner, true, true)
	_, err := testApp.TestSeeds().Services.Conversion.EnsureKEPUB(ctx, owner, bookID)
	require.NoError(t, err)
	require.NoError(
		t,
		testApp.TestSeeds().Services.Books.EnableKoboSync(ctx, owner, bookID),
	)
	rawToken := registerTestDevice(t, owner)

	require.NoError(t, testApp.TestSeeds().Services.Physical.SyncPage(
		ctx, owner, bookID, 5, time.Now().Add(-time.Second),
	))

	rs := koboGetState(t, ts, rawToken, bookID)
	loc, ok := bookmarkLocation(t, rs).(map[string]any)
	require.True(t, ok, "the page entry reaches the Kobo as a span")
	assert.Equal(t, epubtest.PhysicalCh3Href, loc["Source"])
	assert.Equal(t, "KoboSpan", loc["Type"])
}

func TestPhysical_KoboBackfillFollowsCurrentPage(t *testing.T) {
	ctx := context.Background()
	owner := "physical-backfill-" + uuid.NewString()
	bookID := setupPhysicalBook(t, owner, true, true)
	loc := domain.KoboLocation{
		Source: epubtest.PhysicalCh3Href, Type: "KoboSpan", Value: "kobo.1.1",
	}
	svc := testApp.TestSeeds().Services.Books
	require.NoError(t, svc.UpdateReadingProgress(ctx,
		domain.BookReadingState{ //nolint:exhaustruct //optional fields
			UserID: owner, BookID: bookID, Source: domain.ReadingSourceKobo,
			Percent: 70, Location: &loc.Value, KoboLocation: &loc,
		}))

	require.NoError(t, svc.SetKoboPosition(ctx, owner, bookID, loc,
		domain.ReadingPosition{Href: epubtest.PhysicalCh3Href, Offset: 0, Page: 0}))

	require.Eventually(t, func() bool {
		ub, err := svc.GetUserBook(ctx, owner, bookID)
		return err == nil && ub.CurrentPage == 5
	}, 5*time.Second, 20*time.Millisecond)
}

func TestPhysical_SetPhysicalPositionOnlyFillsThatWrite(t *testing.T) {
	ctx := context.Background()
	bookID := setupPhysicalBook(t, userID, false, true)
	states := testApp.TestSeeds().Repositories.ReadingState
	updatedAt, err := states.UpsertIfNewer(ctx,
		domain.BookReadingState{ //nolint:exhaustruct //optional fields
			UserID: userID, BookID: bookID, Source: domain.ReadingSourcePhysical,
			Percent: 30, ReadAt: at(1),
		})
	require.NoError(t, err)
	require.NotNil(t, updatedAt)
	pos := domain.ReadingPosition{Href: epubtest.PhysicalCh2Href, Offset: 4, Page: 0}

	require.NoError(t, states.SetPhysicalPosition(
		ctx, userID, bookID, updatedAt.Add(-time.Second), pos, 40,
	))
	assert.Nil(t, readState(t, bookID).Position, "another write's")

	require.NoError(
		t,
		states.SetPhysicalPosition(ctx, userID, bookID, *updatedAt, pos, 40),
	)
	got := readState(t, bookID)
	assert.Equal(t, &pos, got.Position)
	assert.Equal(t, 40, got.Percent)
	assert.True(t, got.UpdatedAt.After(*updatedAt), "devices get it again")
}
