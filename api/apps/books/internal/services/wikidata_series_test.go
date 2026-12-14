//nolint:testpackage,exhaustruct // testing unexported helpers, fakes
package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/internal/models"
	"tools.xdoubleu.com/apps/books/pkg/wikidata"
	"tools.xdoubleu.com/internal/kit/logging"
	sharedmodels "tools.xdoubleu.com/internal/models"
)

type fakeWikidataStore struct {
	books   []models.Book
	sources []models.SeriesSources
	listErr error
	setErr  error
	set     map[uuid.UUID]*models.BookSeries
}

func (f *fakeWikidataStore) ListBooksForWikidataSeries(
	_ context.Context, _ time.Time, _ int,
) ([]models.Book, error) {
	return f.books, f.listErr
}

func (f *fakeWikidataStore) SetWikidataSeries(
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

func (f *fakeWikidataStore) ListSeriesSources(
	_ context.Context, _ string,
) ([]models.SeriesSources, error) {
	return f.sources, f.listErr
}

func (f *fakeWikidataStore) GetSeriesSources(
	_ context.Context, _ uuid.UUID,
) (*models.SeriesSources, error) {
	if len(f.sources) == 0 {
		return nil, f.listErr
	}
	return &f.sources[0], f.listErr
}

func TestWikidataBookProposal(t *testing.T) {
	name, pos, isbn := "Dune", 1.0, "9780441013593"
	store := &fakeWikidataStore{sources: []models.SeriesSources{{
		Title: "Dune", Authors: []string{"Frank Herbert"}, ISBN13: &isbn,
		WikidataName: &name, WikidataPosition: &pos,
	}}}
	p, err := newWD(store, &fakeWikidata{}).BookProposal(t.Context(), uuid.New())
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.Equal(t, SourceWikidata, p.Source)
	assert.Equal(t, "Dune", p.SeriesName)
	assert.Equal(t, &pos, p.SeriesPosition)
	assert.Equal(t, isbn, p.ISBN13)

	store.sources[0].WikidataName = nil
	p, err = newWD(store, &fakeWikidata{}).BookProposal(t.Context(), uuid.New())
	require.NoError(t, err)
	assert.Nil(t, p)

	store.listErr = errors.New("boom")
	_, err = newWD(store, &fakeWikidata{}).BookProposal(t.Context(), uuid.New())
	require.Error(t, err)
}

type fakeWikidata struct {
	byISBN    map[string]wikidata.Series
	isbnErr   error
	byTitle   *wikidata.Series
	titleErr  error
	isbnCalls int
	titles    []string
}

func (f *fakeWikidata) SeriesByISBN13(
	_ context.Context, _ []string,
) (map[string]wikidata.Series, error) {
	f.isbnCalls++
	return f.byISBN, f.isbnErr
}

func (f *fakeWikidata) SeriesByTitleAuthor(
	_ context.Context, title, _ string,
) (*wikidata.Series, error) {
	f.titles = append(f.titles, title)
	return f.byTitle, f.titleErr
}

func wdBook(title, isbn string, authors ...string) models.Book {
	b := models.Book{
		ID:      uuid.New(),
		Title:   title,
		Authors: authors,
	} //nolint:exhaustruct // partial
	if isbn != "" {
		b.ISBN13 = &isbn
	}
	return b
}

func newWD(store *fakeWikidataStore, c *fakeWikidata) *WikidataSeriesService {
	return NewWikidataSeriesService(logging.NewNopLogger(), store, c)
}

func TestWikidataRefresh_ISBNThenTitleFallback(t *testing.T) {
	pos := 2.0
	byISBN := wdBook("Hit", "111", "A")
	missed := wdBook("Missed", "222", "B")
	noAuthor := wdBook("Anon", "333")
	store := &fakeWikidataStore{books: []models.Book{byISBN, missed, noAuthor}}
	wd := &fakeWikidata{
		byISBN:  map[string]wikidata.Series{"111": {Name: "S", Position: &pos}},
		byTitle: &wikidata.Series{Name: "T", Position: nil},
	}

	n, err := newWD(store, wd).Refresh(context.Background(), 10)

	require.NoError(t, err)
	assert.Equal(t, 2, n)
	assert.Equal(t, "S", store.set[byISBN.ID].Name)
	assert.Equal(t, "T", store.set[missed.ID].Name)
	assert.Nil(t, store.set[noAuthor.ID])
	assert.Contains(t, store.set, noAuthor.ID, "checked with no series")
	assert.Equal(t, []string{"Missed"}, wd.titles)
}

func TestWikidataRefresh_NoSeriesMarksChecked(t *testing.T) {
	b := wdBook("Hamlet", "111", "S")
	store := &fakeWikidataStore{books: []models.Book{b}}

	n, err := newWD(store, &fakeWikidata{}).Refresh(context.Background(), 10)

	require.NoError(t, err)
	assert.Zero(t, n)
	assert.Contains(t, store.set, b.ID)
	assert.Nil(t, store.set[b.ID])
}

func TestWikidataRefresh_FailedBatchLeavesBooksUnchecked(t *testing.T) {
	store := &fakeWikidataStore{books: []models.Book{wdBook("A", "111", "x")}}
	wd := &fakeWikidata{isbnErr: errors.New("boom")}

	_, err := newWD(store, wd).Refresh(context.Background(), 10)

	require.ErrorContains(t, err, "boom")
	assert.Empty(t, store.set)
	assert.Empty(t, wd.titles)
}

func TestWikidataRefresh_TitleFailureStaysUnchecked(t *testing.T) {
	store := &fakeWikidataStore{books: []models.Book{wdBook("A", "", "x")}}
	wd := &fakeWikidata{titleErr: errors.New("slow")}

	_, err := newWD(store, wd).Refresh(context.Background(), 10)

	require.ErrorContains(t, err, "slow")
	assert.Empty(t, store.set)
}

func TestWikidataRefresh_StoreErrors(t *testing.T) {
	wd := &fakeWikidata{byISBN: map[string]wikidata.Series{"111": {Name: "S"}}}

	_, err := newWD(&fakeWikidataStore{listErr: errors.New("db")}, wd).
		Refresh(context.Background(), 1)
	require.ErrorContains(t, err, "db")

	store := &fakeWikidataStore{
		books:  []models.Book{wdBook("A", "111", "x")},
		setErr: errors.New("write"),
	}
	n, err := newWD(store, wd).Refresh(context.Background(), 1)
	require.ErrorContains(t, err, "write")
	assert.Zero(t, n)
}

func TestWikidataRefresh_BatchesISBNs(t *testing.T) {
	var books []models.Book
	for range wikidataISBNBatch + 1 {
		books = append(books, wdBook("t", uuid.NewString(), "a"))
	}
	wd := &fakeWikidata{}

	_, err := newWD(
		&fakeWikidataStore{books: books},
		wd,
	).Refresh(context.Background(), 100)

	require.NoError(t, err)
	assert.Equal(t, 2, wd.isbnCalls)
}

func TestWikidataRefresh_Unconfigured(t *testing.T) {
	n, err := NewWikidataSeriesService(logging.NewNopLogger(), &fakeWikidataStore{}, nil).
		Refresh(context.Background(), 1)
	require.NoError(t, err)
	assert.Zero(t, n)
}

func str(s string) *string { return &s }

func TestCompareSeriesSources(t *testing.T) {
	now := time.Now()
	src := func(hc, wd *string) models.SeriesSources {
		return models.SeriesSources{ //nolint:exhaustruct // partial
			HardcoverName: hc, WikidataName: wd, WikidataCheckedAt: &now,
		}
	}
	unchecked := src(nil, nil)
	unchecked.WikidataCheckedAt = nil
	store := &fakeWikidataStore{sources: []models.SeriesSources{
		src(str("The Wheel of Time"), str("Wheel of Time series")),
		src(str("Discworld"), str("Rincewind")),
		src(str("Dune"), nil),
		src(nil, str("Earthsea")),
		src(nil, nil),
		unchecked,
	}}

	got, err := newWD(
		store,
		&fakeWikidata{},
	).CompareSeriesSources(context.Background(), "u")

	require.NoError(t, err)
	assert.Len(t, got.Agree, 1)
	assert.Len(t, got.Disagree, 1)
	assert.Len(t, got.HardcoverOnly, 1)
	assert.Len(t, got.WikidataOnly, 1)
	assert.Equal(t, 1, got.Unchecked)
}

func TestCompareSeriesSources_StoreError(t *testing.T) {
	_, err := newWD(&fakeWikidataStore{listErr: errors.New("db")}, &fakeWikidata{}).
		CompareSeriesSources(context.Background(), "u")
	require.Error(t, err)
}

func TestNormalizeSeriesName(t *testing.T) {
	assert.Equal(t, "wheel of time", normalizeSeriesName("The Wheel-of-Time series"))
	assert.Equal(t, "series", normalizeSeriesName("Series"))
}

func TestCatalogCompareSeriesSources(t *testing.T) {
	a, b := "A", "B"
	store := &fakeWikidataStore{sources: []models.SeriesSources{
		{HardcoverName: &a, WikidataName: &a},
		{HardcoverName: &a, WikidataName: &b},
	}}
	svc := NewCatalogService(nil, nil, nil, nil, newWD(store, &fakeWikidata{}))

	_, err := svc.CompareSeriesSources(t.Context(), user(string(sharedmodels.RoleUser)))
	require.ErrorIs(t, err, ErrAdminRequired)

	cmp, err := svc.CompareSeriesSources(t.Context(), user(string(sharedmodels.RoleAdmin)))
	require.NoError(t, err)
	assert.Len(t, cmp.Agree, 1)
	assert.Len(t, cmp.Disagree, 1)
}

func TestCatalogGetBookSources_NonAdmin(t *testing.T) {
	svc := NewCatalogService(nil, nil, nil, nil, nil)
	_, err := svc.GetBookSources(
		t.Context(), user(string(sharedmodels.RoleUser)), uuid.New(), "", "",
	)
	require.ErrorIs(t, err, ErrAdminRequired)
}
