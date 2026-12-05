//nolint:testpackage // testing unexported service helpers
package services

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/internal/models"
	"tools.xdoubleu.com/apps/books/pkg/hardcover"
	"tools.xdoubleu.com/internal/kit/logging"
)

type fakeBackfillStore struct {
	books   []models.Book
	listErr error
	setErr  error
	set     map[uuid.UUID]*models.BookSeries
	checked []uuid.UUID
}

func (f *fakeBackfillStore) ListBooksForSeriesBackfill(
	_ context.Context, _ int,
) ([]models.Book, error) {
	return f.books, f.listErr
}

func (f *fakeBackfillStore) MarkSeriesChecked(_ context.Context, id uuid.UUID) error {
	f.checked = append(f.checked, id)
	return nil
}

func (f *fakeBackfillStore) SetBookSeries(
	_ context.Context, id uuid.UUID, s *models.BookSeries,
) error {
	if f.setErr != nil {
		return f.setErr
	}
	if f.set == nil {
		f.set = map[uuid.UUID]*models.BookSeries{}
	}
	f.set[id] = s
	return nil
}

func backfillBook(isbn string) models.Book {
	return models.Book{ID: uuid.New(), ISBN13: &isbn} //nolint:exhaustruct // partial
}

func newBackfillService(
	hc *fakeHCClient,
	store *fakeBackfillStore,
) *BookService {
	return &BookService{ //nolint:exhaustruct // partial
		logger:         logging.NewNopLogger(),
		hardcover:      hc,
		seriesBackfill: store,
	}
}

func TestBackfillSeries(t *testing.T) {
	inSeries := backfillBook("1")
	standalone := backfillBook("2")
	unknown := backfillBook("3")
	store := &fakeBackfillStore{ //nolint:exhaustruct // partial
		books: []models.Book{inSeries, standalone, unknown},
	}
	hc := &fakeHCClient{ //nolint:exhaustruct // partial
		byISBNMap: map[string]*hardcover.ExternalBook{
			"1": {Series: hcDiscworldRef()},
			"2": {},
		},
	}

	n, err := newBackfillService(hc, store).BackfillSeries(context.Background(), 10)
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	assert.Equal(t, "Discworld", store.set[inSeries.ID].Name)
	assert.Len(t, store.set, 1)
	assert.ElementsMatch(t,
		[]uuid.UUID{inSeries.ID, standalone.ID, unknown.ID}, store.checked)
}

func TestBackfillSeries_LookupFailureStaysUnchecked(t *testing.T) {
	store := &fakeBackfillStore{ //nolint:exhaustruct // partial
		books: []models.Book{backfillBook("1")},
	}
	hc := &fakeHCClient{err: errors.New("boom")} //nolint:exhaustruct // partial

	n, err := newBackfillService(hc, store).BackfillSeries(context.Background(), 10)
	require.Error(t, err)
	assert.Zero(t, n)
	assert.Empty(t, store.checked)
}

func TestBackfillSeries_StoreErrors(t *testing.T) {
	hc := &fakeHCClient{ //nolint:exhaustruct // partial
		//nolint:exhaustruct // partial
		byISBN: &hardcover.ExternalBook{Series: hcDiscworldRef()},
	}

	//nolint:exhaustruct // partial
	listFail := &fakeBackfillStore{listErr: errors.New("db")}
	_, err := newBackfillService(hc, listFail).BackfillSeries(context.Background(), 1)
	require.Error(t, err)

	setFail := &fakeBackfillStore{ //nolint:exhaustruct // partial
		books:  []models.Book{backfillBook("1")},
		setErr: errors.New("db"),
	}
	n, err := newBackfillService(hc, setFail).BackfillSeries(context.Background(), 1)
	require.Error(t, err)
	assert.Zero(t, n)
	assert.Empty(t, setFail.checked)
}

func TestBackfillSeries_Unconfigured(t *testing.T) {
	svc := &BookService{} //nolint:exhaustruct // partial
	n, err := svc.BackfillSeries(context.Background(), 1)
	require.NoError(t, err)
	assert.Zero(t, n)
}
