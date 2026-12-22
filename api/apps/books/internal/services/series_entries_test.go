//nolint:testpackage // testing unexported service helpers
package services

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/internal/models"
	"tools.xdoubleu.com/apps/books/pkg/hardcover"
	"tools.xdoubleu.com/internal/kit/database"
	"tools.xdoubleu.com/internal/kit/logging"
)

type fakeSeriesBooks struct {
	SeriesBookStore
	owned map[string][]models.UserBook
	// batchReads and totalWrites count the calls ListSeries makes.
	batchReads, totalWrites int
	totalsErr               error
}

func (f *fakeSeriesBooks) ListUserBooksInSeries(
	_ context.Context,
	_ string,
	name string,
) ([]models.UserBook, error) {
	return f.owned[name], nil
}

func (f *fakeSeriesBooks) ListUserBooksInSeriesNames(
	_ context.Context,
	_ string,
	names []string,
) (map[string][]models.UserBook, error) {
	f.batchReads++
	out := map[string][]models.UserBook{}
	for _, n := range names {
		if b, ok := f.owned[n]; ok {
			out[n] = b
		}
	}
	return out, nil
}

func (f *fakeSeriesBooks) SetSeriesTotals(context.Context, map[string]int) error {
	f.totalWrites++
	return f.totalsErr
}

type fakeSeriesStore struct {
	entries map[string]bool
	started []string
	// notSeries holds names marked "not a reading series".
	notSeries map[string]bool
}

func (f *fakeSeriesStore) AddSeriesEntry(_ context.Context, _, name string) error {
	if _, ok := f.entries[name]; !ok {
		f.entries[name] = false
	}
	return nil
}

func (f *fakeSeriesStore) DropSeries(_ context.Context, _, name string) error {
	f.entries[name] = true
	return nil
}

func (f *fakeSeriesStore) UndoDropSeries(_ context.Context, _, name string) error {
	if _, ok := f.entries[name]; !ok {
		return database.ErrResourceNotFound
	}
	f.entries[name] = false
	return nil
}

func (f *fakeSeriesStore) SetSeriesNotASeries(
	_ context.Context, _, name string, notASeries bool,
) error {
	if notASeries {
		if f.notSeries == nil {
			f.notSeries = map[string]bool{}
		}
		f.notSeries[name] = true
		if _, ok := f.entries[name]; !ok {
			f.entries[name] = false
		}
		return nil
	}
	if _, ok := f.entries[name]; !ok {
		return database.ErrResourceNotFound
	}
	delete(f.notSeries, name)
	if !f.entries[name] {
		delete(f.entries, name)
	}
	return nil
}

func (f *fakeSeriesStore) ListSeriesEntries(
	context.Context,
	string,
) ([]models.SeriesEntry, error) {
	var out []models.SeriesEntry
	for name, dropped := range f.entries {
		out = append(out, models.SeriesEntry{
			Name: name, Dropped: dropped, NotASeries: f.notSeries[name],
		})
	}
	return out, nil
}

func (f *fakeSeriesStore) ListStartedSeriesNames(
	context.Context,
	string,
) ([]string, error) {
	return f.started, nil
}

func withStatus(ub models.UserBook, status string) models.UserBook {
	ub.Status = status
	return ub
}

func seriesService(
	owned []models.UserBook,
	hc hardcover.Client,
	store *fakeSeriesStore,
) *BookService {
	books := &fakeSeriesBooks{ //nolint:exhaustruct // partial
		owned: map[string][]models.UserBook{"Discworld": owned},
	}
	return &BookService{ //nolint:exhaustruct // partial
		logger:      logging.NewNopLogger(),
		stores:      bookStores{series: books}, //nolint:exhaustruct // partial
		seriesStore: store,
		hardcover:   hc,
		seriesCache: newSeriesCache(),
	}
}

func newSeriesStore() *fakeSeriesStore {
	store := &fakeSeriesStore{} //nolint:exhaustruct // partial
	store.entries = map[string]bool{"Discworld": false}
	return store
}

func discworldHC() *fakeHCClient {
	return &fakeHCClient{ //nolint:exhaustruct // partial
		series: &hardcover.Series{
			Name:  "Discworld",
			Total: iptr(3),
			Books: []hardcover.SeriesBook{
				volume(1, "One"), volume(2, "Two"), volume(3, "Three"),
			},
		},
	}
}

func onlySeries(t *testing.T, svc *BookService) SeriesSummary {
	t.Helper()
	got, err := svc.ListSeries(context.Background(), "u")
	require.NoError(t, err)
	require.Len(t, got, 1)
	return got[0]
}

func TestListSeries_States(t *testing.T) {
	one := ownedInSeries("One", fptr(1))
	two := ownedInSeries("Two", fptr(2))
	three := ownedInSeries("Three", fptr(3))

	for _, tc := range []struct {
		name      string
		owned     []models.UserBook
		dropped   bool
		want      SeriesState
		wantNext  string
		nextOwned bool
	}{
		{"wanted, nothing owned", nil, false, SeriesWanted, "One", false},
		{
			"wanted, unread owned",
			[]models.UserBook{withStatus(one, models.StatusToRead)},
			false, SeriesWanted, "One", true,
		},
		{
			"in progress, next is Hardcover-only",
			[]models.UserBook{withStatus(one, models.StatusRead)},
			false, SeriesInProgress, "Two", false,
		},
		{
			"in progress, currently reading",
			[]models.UserBook{withStatus(one, models.StatusReading)},
			false, SeriesInProgress, "One", true,
		},
		{
			"in progress, next is owned",
			[]models.UserBook{
				withStatus(one, models.StatusRead),
				withStatus(two, models.StatusToRead),
			},
			false, SeriesInProgress, "Two", true,
		},
		{
			"finished",
			[]models.UserBook{
				withStatus(one, models.StatusRead),
				withStatus(two, models.StatusRead),
				withStatus(three, models.StatusRead),
			},
			false, SeriesFinished, "", false,
		},
		{
			"dropped wins",
			[]models.UserBook{withStatus(one, models.StatusRead)},
			true, SeriesDropped, "Two", false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newSeriesStore()
			store.entries["Discworld"] = tc.dropped
			got := onlySeries(t, seriesService(tc.owned, discworldHC(), store))

			assert.Equal(t, tc.want, got.State)
			assert.Equal(t, 3, *got.Total)
			if tc.wantNext == "" {
				assert.Nil(t, got.Next)
				return
			}
			require.NotNil(t, got.Next)
			assert.Equal(t, tc.wantNext, got.Next.Title)
			assert.Equal(t, tc.nextOwned, got.Next.Owned)
		})
	}
}

func TestListSeries_StartedWithoutEntry(t *testing.T) {
	store := &fakeSeriesStore{
		entries: map[string]bool{}, started: []string{"Discworld"}, notSeries: nil,
	}
	owned := []models.UserBook{
		withStatus(ownedInSeries("One", fptr(1)), models.StatusRead),
	}
	got := onlySeries(t, seriesService(owned, discworldHC(), store))
	assert.Equal(t, SeriesInProgress, got.State)
}

func TestListSeries_HardcoverDown(t *testing.T) {
	hc := &fakeHCClient{err: errors.New("boom")} //nolint:exhaustruct // partial
	owned := []models.UserBook{
		withStatus(ownedInSeries("One", fptr(1)), models.StatusRead),
		withStatus(ownedInSeries("Two", fptr(2)), models.StatusToRead),
	}
	got := onlySeries(t, seriesService(owned, hc, newSeriesStore()))
	assert.True(t, got.ExternalUnavailable)
	assert.Equal(t, SeriesInProgress, got.State)
	require.NotNil(t, got.Next)
	assert.Equal(t, "Two", got.Next.Title)

	finished := []models.UserBook{
		withStatus(ownedInSeries("One", fptr(1)), models.StatusRead),
	}
	got = onlySeries(t, seriesService(finished, hc, newSeriesStore()))
	assert.Equal(t, SeriesFinished, got.State, "library-only state")
	assert.Nil(t, got.Next)
}

func TestSeriesDropAndUndo(t *testing.T) {
	ctx := context.Background()
	store := &fakeSeriesStore{entries: map[string]bool{}} //nolint:exhaustruct // partial
	svc := seriesService(nil, discworldHC(), store)

	require.ErrorIs(
		t, svc.UndoDropSeries(ctx, "u", "Discworld"), database.ErrResourceNotFound,
	)

	require.NoError(t, svc.AddSeries(ctx, "u", "Discworld"))
	assert.Equal(t, SeriesWanted, onlySeries(t, svc).State)

	require.NoError(t, svc.DropSeries(ctx, "u", "Discworld"))
	assert.Equal(t, SeriesDropped, onlySeries(t, svc).State)

	require.NoError(t, svc.AddSeries(ctx, "u", "Discworld"))
	assert.Equal(t, SeriesDropped, onlySeries(t, svc).State, "add keeps the flag")

	require.NoError(t, svc.UndoDropSeries(ctx, "u", "Discworld"))
	assert.Equal(t, SeriesWanted, onlySeries(t, svc).State)
}

func TestNextVolume_UnpositionedFallsBackToTitle(t *testing.T) {
	ub := ownedInSeries("Short Story", nil)
	next := nextVolume(SeriesEntry{UserBook: &ub}) //nolint:exhaustruct // partial
	assert.Equal(t, "Short Story", next.Title)
	assert.True(t, next.Owned)
	assert.Nil(t, next.Position)
}

func TestListSeries_PublisherCollectionsNeverStarted(t *testing.T) {
	store := newSeriesStore()
	store.entries = map[string]bool{}
	store.started = []string{"Dune Universe (Chronological)", "Discworld"}
	svc := seriesService(
		[]models.UserBook{withStatus(ownedInSeries("One", fptr(1)), models.StatusRead)},
		discworldHC(), store,
	)

	got, err := svc.ListSeries(context.Background(), "u")
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "Discworld", got[0].Name)

	// An explicit want still lists a collection.
	store.entries = map[string]bool{"Dune Universe (Chronological)": false}
	got, err = svc.ListSeries(context.Background(), "u")
	require.NoError(t, err)
	assert.Len(t, got, 2)
}

func TestSeriesNotASeries(t *testing.T) {
	ctx := context.Background()
	store := &fakeSeriesStore{
		entries: map[string]bool{}, started: []string{"Discworld"}, notSeries: nil,
	}
	owned := []models.UserBook{
		withStatus(ownedInSeries("One", fptr(1)), models.StatusRead),
	}
	svc := seriesService(owned, discworldHC(), store)

	require.ErrorIs(
		t, svc.SetSeriesNotASeries(ctx, "u", "Discworld", false),
		database.ErrResourceNotFound,
	)
	assert.Equal(t, SeriesInProgress, onlySeries(t, svc).State)

	require.NoError(t, svc.SetSeriesNotASeries(ctx, "u", "Discworld", true))
	got := onlySeries(t, svc)
	assert.Equal(t, SeriesNotASeries, got.State)
	assert.Nil(t, got.Next, "no next volume nudges")
	assert.Nil(t, got.Total)

	view, err := svc.GetSeries(ctx, "u", "Discworld")
	require.NoError(t, err)
	assert.True(t, view.NotASeries)
	assert.NotEmpty(t, view.Entries, "volumes are still listed")

	require.NoError(t, svc.SetSeriesNotASeries(ctx, "u", "Discworld", false))
	assert.Equal(t, SeriesInProgress, onlySeries(t, svc).State)
	view, err = svc.GetSeries(ctx, "u", "Discworld")
	require.NoError(t, err)
	assert.False(t, view.NotASeries)
}

func TestSeriesNotASeries_WinsOverDropped(t *testing.T) {
	ctx := context.Background()
	store := &fakeSeriesStore{entries: map[string]bool{}} //nolint:exhaustruct // partial
	svc := seriesService(nil, discworldHC(), store)

	require.NoError(t, svc.DropSeries(ctx, "u", "Discworld"))
	require.NoError(t, svc.SetSeriesNotASeries(ctx, "u", "Discworld", true))
	assert.Equal(t, SeriesNotASeries, onlySeries(t, svc).State)

	require.NoError(t, svc.SetSeriesNotASeries(ctx, "u", "Discworld", false))
	assert.Equal(t, SeriesDropped, onlySeries(t, svc).State, "dropped kept")
}

func TestListSeries_LoneUnpositionedBookIsNotASeries(t *testing.T) {
	store := newSeriesStore()
	store.entries = map[string]bool{}
	store.started = []string{"Discworld"}
	hc := &fakeHCClient{ //nolint:exhaustruct // partial
		series: &hardcover.Series{Name: "Discworld", Total: iptr(9), Books: nil},
	}
	lone := []models.UserBook{
		withStatus(ownedInSeries("Fahrenheit 451", nil), models.StatusRead),
	}

	got, err := seriesService(lone, hc, store).ListSeries(context.Background(), "u")
	require.NoError(t, err)
	assert.Empty(t, got)

	// A positioned lone volume is still a series.
	one := []models.UserBook{
		withStatus(ownedInSeries("One", fptr(1)), models.StatusRead),
	}
	got, err = seriesService(one, hc, store).ListSeries(context.Background(), "u")
	require.NoError(t, err)
	assert.Len(t, got, 1)
}

func TestListSeries_UnpositionedVolumeAmongOthersStays(t *testing.T) {
	store := newSeriesStore()
	owned := []models.UserBook{
		withStatus(ownedInSeries("One", fptr(1)), models.StatusRead),
		withStatus(ownedInSeries("Side Story", nil), models.StatusToRead),
	}
	hc := &fakeHCClient{ //nolint:exhaustruct // partial
		series: &hardcover.Series{Name: "Discworld", Total: iptr(1), Books: nil},
	}
	got := onlySeries(t, seriesService(owned, hc, store))
	assert.Equal(t, "Discworld", got.Name)
}

func TestListSeries_BatchesPerSeriesStoreCalls(t *testing.T) {
	store := newSeriesStore()
	owned := map[string][]models.UserBook{}
	for _, name := range []string{"A", "B", "C", "D", "E"} {
		store.entries[name] = false
		owned[name] = []models.UserBook{ownedInSeries("One", fptr(1))}
	}
	books := &fakeSeriesBooks{owned: owned} //nolint:exhaustruct // partial
	svc := &BookService{                    //nolint:exhaustruct // partial
		logger:      logging.NewNopLogger(),
		stores:      bookStores{series: books}, //nolint:exhaustruct // partial
		seriesStore: store,
		hardcover:   discworldHC(),
		seriesCache: newSeriesCache(),
	}

	got, err := svc.ListSeries(context.Background(), "u")
	require.NoError(t, err)
	assert.Len(t, got, 6)
	assert.Equal(t, 1, books.batchReads, "one read for all series")
	assert.Equal(t, 1, books.totalWrites, "one total write for all series")
}

func TestGetSeries_TotalCacheFailureIsNotFatal(t *testing.T) {
	svc := seriesService(nil, discworldHC(), newSeriesStore())
	books, ok := svc.stores.series.(*fakeSeriesBooks)
	require.True(t, ok)
	books.totalsErr = errors.New("db")

	view, err := svc.GetSeries(context.Background(), "u", "Discworld")
	require.NoError(t, err)
	assert.Equal(t, 3, *view.Total)
}
