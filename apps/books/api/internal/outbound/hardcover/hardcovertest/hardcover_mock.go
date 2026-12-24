package hardcovertest

import (
	"context"

	"tools.xdoubleu.com/apps/books/api/internal/services"
)

// MockHardcoverClient returns the same canned book from both Search and
// GetByISBN. Used for happy-path tests that require the Hardcover client.
type MockHardcoverClient struct{}

func (m MockHardcoverClient) Search(
	_ context.Context,
	_ string,
) ([]services.HardcoverBook, error) {
	book := hcOdysseyBook()
	return []services.HardcoverBook{book}, nil
}

func (m MockHardcoverClient) GetByISBN(
	_ context.Context,
	_ string,
) (*services.HardcoverBook, error) {
	book := hcOdysseyBook()
	return &book, nil
}

// GetSeries returns the canned book as the series' only volume.
func (m MockHardcoverClient) GetSeries(
	_ context.Context,
	name string,
) (*services.HardcoverSeries, error) {
	total := 2
	return &services.HardcoverSeries{
		Name:  name,
		Total: &total,
		Books: []services.HardcoverSeriesBook{{Position: 1, Book: hcOdysseyBook()}},
	}, nil
}

func NewMockHardcoverClient() services.HardcoverClient {
	return MockHardcoverClient{}
}

func hcOdysseyBook() services.HardcoverBook {
	isbn := testBookISBN13
	cover := "https://hardcover.app/cover.jpg"
	desc := testBookDesc
	pages := 300
	readers := 2500
	return services.HardcoverBook{
		Title:       testBookTitle,
		Authors:     []string{testBookAuthor},
		ISBN13:      &isbn,
		CoverURL:    &cover,
		Description: &desc,
		PageCount:   &pages,
		Series:      nil,
		SeriesAlts:  nil,
		Readers:     &readers,
	}
}

// MockEmptyHardcoverClient returns no results and ErrNotFound — used to keep
// Hardcover "configured but confirmed absent" in tests without claiming every
// test book.
type MockEmptyHardcoverClient struct{}

func (m MockEmptyHardcoverClient) Search(
	_ context.Context,
	_ string,
) ([]services.HardcoverBook, error) {
	return nil, nil
}

func (m MockEmptyHardcoverClient) GetByISBN(
	_ context.Context,
	_ string,
) (*services.HardcoverBook, error) {
	return nil, services.ErrNoHardcoverBook
}

func (m MockEmptyHardcoverClient) GetSeries(
	_ context.Context,
	_ string,
) (*services.HardcoverSeries, error) {
	return nil, services.ErrNoHardcoverBook
}

func NewMockEmptyHardcoverClient() services.HardcoverClient {
	return MockEmptyHardcoverClient{}
}
