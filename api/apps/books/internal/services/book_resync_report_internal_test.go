package services

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/internal/models"
	"tools.xdoubleu.com/apps/books/pkg/hardcover"
	"tools.xdoubleu.com/apps/books/pkg/objectstore"
	"tools.xdoubleu.com/internal/kit/logging"
)

func TestScanResync_ReportsSourcesAndSeries(t *testing.T) {
	isbn := "9780552131063"
	missing := "9780140449112"
	//nolint:exhaustruct // partial
	repo := &fakeBooksResync{books: []models.Book{
		{ID: uuid.New(), Title: "Mort", ISBN13: &isbn},
		{ID: uuid.New(), Title: "Obscure", ISBN13: &missing},
		{ID: uuid.New()},
	}}
	hc := &fakeHCClient{ //nolint:exhaustruct // partial
		byISBN: &hardcover.ExternalBook{ //nolint:exhaustruct // partial
			Title: "Mort", ISBN13: &isbn, Series: hcDiscworldRef(),
		},
	}
	svc := &BookService{ //nolint:exhaustruct // partial
		logger:      logging.NewNopLogger(),
		resync:      fakeResyncStores(repo),
		hardcover:   hc,
		objectStore: objectstore.NewFake(),
	}

	report, err := svc.ScanResync(
		context.Background(), logging.NewNopLogger(), nil, true,
	)
	require.NoError(t, err)

	assert.Equal(t, 3, report.Books)
	require.Contains(t, report.Sources, "hardcover")
	assert.Equal(t, 2, report.Sources["hardcover"].Matched+
		report.Sources["hardcover"].NotFound, "the unsearchable book is not counted")
	assert.Equal(t, len(repo.replaced), report.Proposals)
	assert.Positive(t, report.SeriesFilled)
	assert.True(t, report.Changed())
	assert.Contains(t, report.Text(), "hardcover:")
}

func TestScanResync_SkippedAndErrorsCounted(t *testing.T) {
	isbn := "9780552131063"
	found := true
	//nolint:exhaustruct // partial
	known := models.Book{
		ID: uuid.New(), Title: "Known", ISBN13: &isbn, HardcoverFound: &found,
	}
	repo := &fakeBooksResync{books: []models.Book{known}} //nolint:exhaustruct // partial
	svc := &BookService{                                  //nolint:exhaustruct // partial
		logger:      logging.NewNopLogger(),
		resync:      fakeResyncStores(repo),
		hardcover:   &fakeHCClient{}, //nolint:exhaustruct // partial
		objectStore: objectstore.NewFake(),
	}

	report, err := svc.ScanResync(
		context.Background(), logging.NewNopLogger(), nil, false,
	)
	require.NoError(t, err)
	assert.Equal(t, 1, report.Sources["hardcover"].Skipped)
}
