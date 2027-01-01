package books_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
)

// putStoreState PUTs a store book's Reading state at percent.
func putStoreState(
	t *testing.T,
	ts *httptest.Server,
	rawToken, storeID string,
	percent float64,
) {
	t.Helper()
	putStoreStateStatus(t, ts, rawToken, storeID, percent, "Reading")
}

func putStoreStateStatus(
	t *testing.T,
	ts *httptest.Server,
	rawToken, storeID string,
	percent float64,
	status string,
) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"ReadingStates": []map[string]any{{
		"EntitlementId": storeID,
		"CurrentBookmark": map[string]any{
			"ProgressPercent": percent,
			"LastModified":    time.Now().UTC().Format(time.RFC3339),
		},
		"StatusInfo": map[string]any{"Status": status},
	}}})
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(koboReq(t, http.MethodPut,
		koboURL(ts, rawToken, "/v1/library/"+storeID+"/state"), body))
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

// eventuallyStoreOutcome waits for ListKoboStoreBooks to report outcome for
// storeID and returns that entry.
func eventuallyStoreOutcome(
	t *testing.T,
	storeID string,
	outcome domain.KoboStoreOutcome,
) *domain.KoboStoreBookStatus {
	t.Helper()
	books := testApp.TestSeeds().Services.Books
	var found *domain.KoboStoreBookStatus
	require.Eventually(t, func() bool {
		resp, err := books.ListKoboStoreBooks(context.Background(), userID)
		require.NoError(t, err)
		for i := range resp {
			b := resp[i]
			if b.EntitlementID == storeID && b.LastOutcome == outcome {
				found = &b
				return true
			}
		}
		return false
	}, 5*time.Second, 20*time.Millisecond)
	return found
}

// TestKoboPutState_StoreBook_RecordsMirrorOutcome: each store-book state PUT
// records what mirroring it did, visible through ListKoboStoreBooks.
func TestKoboPutState_StoreBook_RecordsMirrorOutcome(t *testing.T) {
	isbn := testISBN("outcome-" + uuid.NewString())
	title := "Outcome Book " + isbn
	bookID := addStoreLibraryBook(t, userID, title, isbn, "Some Author")

	upstream := koboStoreUpstream(t, nil, []any{
		map[string]any{"Title": title, "Isbn": isbn},
	})
	ts := httptest.NewServer(getRoutesWithKoboUpstream(t, upstream.URL))
	t.Cleanup(ts.Close)
	rawToken := registerTestDevice(t, userID)
	storeID := uuid.NewString()

	putStoreState(t, ts, rawToken, storeID, 30)
	got := eventuallyStoreOutcome(t, storeID, domain.KoboStoreMirrored)
	require.NotNil(t, got.Match)
	assert.Equal(t, bookID.String(), got.Match.BookID.String())
	assert.Equal(t, title, got.Match.Book.Title)
	require.NotNil(t, got.ISBN13)
	assert.Equal(t, isbn, *got.ISBN13)
	require.NotNil(t, got.LastPercent)
	assert.EqualValues(t, 30, *got.LastPercent)
	assert.NotNil(t, got.LastReadAt)
	assert.NotNil(t, got.LastMirroredAt)

	putStoreState(t, ts, rawToken, storeID, 10)
	eventuallyStoreOutcome(t, storeID, domain.KoboStoreNotNewer)

	putStoreStateStatus(t, ts, rawToken, storeID, 0, "ReadyToRead")
	got = eventuallyStoreOutcome(t, storeID, domain.KoboStoreNoProgress)
	assert.EqualValues(t, 0, *got.LastPercent)

	eventuallyPercent(t, userID, bookID, 30)
}

// TestKoboPutState_StoreBook_FractionalPercentMirrors: progress under half a
// percent still mirrors, as 1%.
func TestKoboPutState_StoreBook_FractionalPercentMirrors(t *testing.T) {
	isbn := testISBN("fraction-" + uuid.NewString())
	title := "Fraction Book " + isbn
	bookID := addStoreLibraryBook(t, userID, title, isbn, "Some Author")

	upstream := koboStoreUpstream(t, nil, []any{
		map[string]any{"Title": title, "Isbn": isbn},
	})
	ts := httptest.NewServer(getRoutesWithKoboUpstream(t, upstream.URL))
	t.Cleanup(ts.Close)
	storeID := uuid.NewString()

	putStoreState(t, ts, registerTestDevice(t, userID), storeID, 0.3)

	got := eventuallyStoreOutcome(t, storeID, domain.KoboStoreMirrored)
	require.NotNil(t, got.LastPercent)
	assert.EqualValues(t, 1, *got.LastPercent)
	eventuallyPercent(t, userID, bookID, 1)
}

// TestKoboPutState_OpenedStoreBook_MirrorsOnePercentInPercentMode: a store
// book of unknown ownership, opened on the Kobo at 0%, mirrors as 1% and
// moves to percent mode without being tagged owned.
func TestKoboPutState_OpenedStoreBook_MirrorsOnePercentInPercentMode(t *testing.T) {
	owner := "kobo-store-opened-" + uuid.NewString()
	isbn := testISBN(owner)
	bookID := addStoreLibraryBook(t, owner, "Opened "+owner, isbn, "Some Author")

	upstream := koboStoreUpstream(t, nil, []any{
		map[string]any{"Title": "Opened", "Isbn": isbn},
	})
	ts := httptest.NewServer(getRoutesWithKoboUpstream(t, upstream.URL))
	t.Cleanup(ts.Close)

	putStoreState(t, ts, registerTestDevice(t, owner), uuid.NewString(), 0)

	eventuallyPercent(t, owner, bookID, 1)
	assert.Equal(t, domain.ProgressModePercent, progressMode(t, owner, bookID))
	assert.False(t, hasOwnBol(t, owner, bookID))
}

// TestKoboPutState_UnmatchedStoreBook_RecordsNoMatch: a store book with no
// library match keeps its reported progress and says why it wasn't mirrored.
func TestKoboPutState_UnmatchedStoreBook_RecordsNoMatch(t *testing.T) {
	upstream := koboStoreUpstream(t, nil, []any{map[string]any{
		"Title":        "Not In The Library " + uuid.NewString(),
		"Contributors": []string{"Nobody"},
	}})
	ts := httptest.NewServer(getRoutesWithKoboUpstream(t, upstream.URL))
	t.Cleanup(ts.Close)
	storeID := uuid.NewString()

	putStoreState(t, ts, registerTestDevice(t, userID), storeID, 20)

	got := eventuallyStoreOutcome(t, storeID, domain.KoboStoreNoMatch)
	assert.Nil(t, got.Match)
	assert.Equal(t, []string{"Nobody"}, got.Authors)
	require.NotNil(t, got.LastPercent)
	assert.EqualValues(t, 20, *got.LastPercent)
}

// TestKoboSync_StoreBook_ListedBeforeAnyMirror: a synced store book is listed
// with its match before a reading state is mirrored.
func TestKoboSync_StoreBook_ListedBeforeAnyMirror(t *testing.T) {
	isbn := testISBN("listed-" + uuid.NewString())
	bookID := addStoreLibraryBook(t, userID, "Listed "+isbn, isbn, "Some Author")
	storeID := uuid.NewString()

	upstream := koboStoreUpstream(t, []any{
		map[string]any{"NewEntitlement": map[string]any{
			"BookEntitlement": map[string]any{
				"Id": storeID, "Accessibility": "Full", "IsRemoved": false,
			},
			"BookMetadata": map[string]any{"Title": "Listed", "Isbn": isbn},
		}},
	}, nil)
	ts := httptest.NewServer(getRoutesWithKoboUpstream(t, upstream.URL))
	t.Cleanup(ts.Close)

	koboStoreSync(t, ts, registerTestDevice(t, userID))

	got := eventuallyStoreOutcome(t, storeID, domain.KoboStoreUnrecorded)
	require.NotNil(t, got.Match)
	assert.Equal(t, bookID.String(), got.Match.BookID.String())
	assert.NotNil(t, got.Owned)
	assert.True(t, *got.Owned)
	assert.Nil(t, got.LastPercent)
	assert.Nil(t, got.LastMirroredAt)
}

// TestKoboPutState_OutcomeWriteFails_StillMirrors: failing to record the
// outcome doesn't undo the mirrored progress.
func TestKoboPutState_OutcomeWriteFails_StillMirrors(t *testing.T) {
	owner := "kobo-store-outcomefail-" + uuid.NewString()
	isbn := testISBN(owner)
	bookID := addStoreLibraryBook(t, owner, "Outcome Fail "+owner, isbn, "A")
	upstream := koboStoreUpstream(t, nil, []any{
		map[string]any{"Title": "x", "Isbn": isbn},
	})
	ts := httptest.NewServer(getRoutesWithFailingDB(t, upstream.URL,
		"UPDATE books.kobo_store_books"))
	t.Cleanup(ts.Close)

	putStoreState(t, ts, registerTestDevice(t, owner), uuid.NewString(), 25)

	eventuallyPercent(t, owner, bookID, 25)
}
