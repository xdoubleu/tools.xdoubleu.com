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

// writeProgress applies a reading-progress write through the service.
func writeProgress(t *testing.T, state domain.BookReadingState) {
	t.Helper()
	state.UserID = userID
	require.NoError(t, testApp.TestSeeds().Services.Books.UpdateReadingProgress(
		context.Background(), state,
	))
}

func readState(t *testing.T, bookID uuid.UUID) *domain.BookReadingState {
	t.Helper()
	got, err := testApp.TestSeeds().Services.Books.GetReadingState(
		context.Background(), userID, bookID,
	)
	require.NoError(t, err)
	return got
}

func at(minutesAgo int) *time.Time {
	t := time.Now().Add(-time.Duration(minutesAgo) * time.Minute).UTC()
	return &t
}

func epubPos(href string, offset int) *domain.ReadingPosition {
	return &domain.ReadingPosition{Href: href, Offset: offset, Page: 0}
}

func pdfPage(page int) *domain.ReadingPosition {
	return &domain.ReadingPosition{Href: "", Offset: 0, Page: page}
}

func koboLoc(value string) *domain.KoboLocation {
	return &domain.KoboLocation{
		Source: "OEBPS/ch1.xhtml", Type: "KoboSpan", Value: value,
	}
}

func TestReadingProgress_NewerReadAtWins(t *testing.T) {
	book := addUniqueBook(t)
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 20, ReadAt: at(10),
	})
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 30, ReadAt: at(5),
		Position: epubPos("OEBPS/ch2.xhtml", 42),
	})

	got := readState(t, book.ID)
	assert.Equal(t, 30, got.Percent)
	require.NotNil(t, got.Position)
	assert.Equal(t, "OEBPS/ch2.xhtml", got.Position.Href)
	assert.Equal(t, 42, got.Position.Offset)
	require.NotNil(t, got.ReadAt)
	assert.WithinDuration(t, *at(5), *got.ReadAt, time.Second)
}

func TestReadingProgress_OlderReadAtIgnored(t *testing.T) {
	book := addUniqueBook(t)
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 50, ReadAt: at(5),
		Position: epubPos("a.xhtml", 7),
	})
	// An offline device replaying an older read is a no-op, not an error.
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 80, ReadAt: at(10),
		Position: epubPos("b.xhtml", 1),
	})

	got := readState(t, book.ID)
	assert.Equal(t, 50, got.Percent)
	assert.Equal(t, "a.xhtml", got.Position.Href)
}

func TestReadingProgress_NewerWebWriteMovesBackwards(t *testing.T) {
	book := addUniqueBook(t)
	seedUserBook(t, book.ID, domain.StatusReading)
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceKobo, Percent: 70, ReadAt: at(10),
		Location: &koboLoc("kobo.9.1").Value, KoboLocation: koboLoc("kobo.9.1"),
	})
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 40, ReadAt: at(1),
		Position: pdfPage(12),
	})

	got := readState(t, book.ID)
	assert.Equal(t, 40, got.Percent)
	assert.Equal(t, domain.ReadingSourceWeb, got.Source)
	assert.Nil(t, got.KoboLocation)
	require.NotNil(t, got.Position)
	assert.Equal(t, 12, got.Position.Page)

	ub, err := testApp.TestSeeds().Repositories.Books.GetUserBook(
		context.Background(), userID, book.ID,
	)
	require.NoError(t, err)
	assert.Equal(t, 40, ub.ProgressPercent)
}

func TestReadingProgress_KoboWithLocationMovesBackwardsWhenNewer(t *testing.T) {
	book := addUniqueBook(t)
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 60, ReadAt: at(10),
	})
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceKobo, Percent: 35, ReadAt: at(1),
		Location: &koboLoc("kobo.3.2").Value, KoboLocation: koboLoc("kobo.3.2"),
	})

	got := readState(t, book.ID)
	assert.Equal(t, 35, got.Percent)
	assert.Nil(t, got.Position)
	require.NotNil(t, got.KoboLocation)
	assert.Equal(t, "kobo.3.2", got.KoboLocation.Value)
}

func TestReadingProgress_KoboWithoutLocationNeverRegresses(t *testing.T) {
	book := addUniqueBook(t)
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 60, ReadAt: at(10),
	})
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceKobo, Percent: 35, ReadAt: at(1),
	})

	assert.Equal(t, 60, readState(t, book.ID).Percent)
}

func TestReadingProgress_KoboAtZeroNeverRegresses(t *testing.T) {
	book := addUniqueBook(t)
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 60, ReadAt: at(10),
	})
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceKobo, Percent: 0, ReadAt: at(1),
		Location: &koboLoc("kobo.1.1").Value, KoboLocation: koboLoc("kobo.1.1"),
	})

	assert.Equal(t, 60, readState(t, book.ID).Percent)
}

// A newer 0% write from the web reader (an open-time settle) must not clobber
// the stored position, or the list's percent and the resume would diverge.
func TestReadingProgress_WebAtZeroNeverRegresses(t *testing.T) {
	book := addUniqueBook(t)
	seedUserBook(t, book.ID, domain.StatusToRead)
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 36, ReadAt: at(10),
	})
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 0, ReadAt: at(1),
	})

	state := readState(t, book.ID)
	assert.Equal(t, 36, state.Percent)
	ub, err := testApp.TestSeeds().Repositories.Books.GetUserBook(
		context.Background(), userID, book.ID,
	)
	require.NoError(t, err)
	assert.Equal(t, 36, ub.ProgressPercent)
}

func TestReadingProgress_NoReadAtUsesNow(t *testing.T) {
	book := addUniqueBook(t)
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 60, ReadAt: at(1),
	})
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceManual, Percent: 10,
	})

	got := readState(t, book.ID)
	assert.Equal(t, 10, got.Percent)
	require.NotNil(t, got.ReadAt)
	assert.WithinDuration(t, time.Now(), *got.ReadAt, time.Minute)
}

func TestReadingProgress_FutureReadAtClampedToNow(t *testing.T) {
	book := addUniqueBook(t)
	future := time.Now().Add(24 * time.Hour)
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 60, ReadAt: &future,
	})
	got := readState(t, book.ID)
	require.NotNil(t, got.ReadAt)
	assert.WithinDuration(t, time.Now(), *got.ReadAt, time.Minute)

	// A skewed clock can't pin the position: the next real read still wins.
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 61,
		ReadAt: new(time.Now().Add(time.Second)),
	})
	assert.Equal(t, 61, readState(t, book.ID).Percent)
}

func TestReadingProgress_LegacyRowComparesAgainstUpdatedAt(t *testing.T) {
	book := addUniqueBook(t)
	// A row from before read_at existed.
	_, err := testDB.Exec(context.Background(), `
		INSERT INTO books.book_reading_state
		    (user_id, book_id, source, percent, updated_at)
		VALUES ($1, $2, 'kobo', 50, now() - interval '5 minutes')
	`, userID, book.ID)
	require.NoError(t, err)

	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 20, ReadAt: at(10),
	})
	assert.Equal(t, 50, readState(t, book.ID).Percent)

	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 20, ReadAt: at(1),
	})
	assert.Equal(t, 20, readState(t, book.ID).Percent)
}

func TestReadingProgress_PositionStoredNeutrally(t *testing.T) {
	book := addUniqueBook(t)
	other := addUniqueBook(t)
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: book.ID, Source: domain.ReadingSourceWeb, Percent: 5,
		Position: epubPos("OEBPS/Text/ch1.xhtml", 0),
	})
	writeProgress(t, domain.BookReadingState{ //nolint:exhaustruct //optional fields
		BookID: other.ID, Source: domain.ReadingSourceWeb, Percent: 5,
		Position: pdfPage(3),
	})

	var epub, pdf string
	require.NoError(t, testDB.QueryRow(context.Background(), `
		SELECT position::text FROM books.book_reading_state
		WHERE user_id = $1 AND book_id = $2
	`, userID, book.ID).Scan(&epub))
	require.NoError(t, testDB.QueryRow(context.Background(), `
		SELECT position::text FROM books.book_reading_state
		WHERE user_id = $1 AND book_id = $2
	`, userID, other.ID).Scan(&pdf))
	assert.JSONEq(t, `{"href":"OEBPS/Text/ch1.xhtml","offset":0}`, epub)
	assert.JSONEq(t, `{"page":3}`, pdf)
}
