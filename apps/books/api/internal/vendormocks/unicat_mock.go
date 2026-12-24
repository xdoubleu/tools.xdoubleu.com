package vendormocks

import (
	"context"

	"tools.xdoubleu.com/apps/books/api/internal/services"
)

// MockUniCatClient returns the same canned book from both Search and
// GetByISBN. Used for happy-path tests that require the UniCat client.
type MockUniCatClient struct{}

func (m MockUniCatClient) Search(
	_ context.Context,
	_ string,
) ([]services.UniCatBook, error) {
	book := ucOdysseyBook()
	return []services.UniCatBook{book}, nil
}

func (m MockUniCatClient) GetByISBN(
	_ context.Context,
	_ string,
) (*services.UniCatBook, error) {
	book := ucOdysseyBook()
	return &book, nil
}

func NewMockUniCatClient() services.UniCatClient {
	return MockUniCatClient{}
}

func ucOdysseyBook() services.UniCatBook {
	isbn := testBookISBN13
	desc := testBookDesc
	return services.UniCatBook{ //nolint:exhaustruct //UniCat has no cover images
		Title:       testBookTitle,
		Authors:     []string{testBookAuthor},
		ISBN13:      &isbn,
		Description: &desc,
	}
}

// MockEmptyUniCatClient returns no results and ErrNotFound — used to keep
// UniCat "configured but confirmed absent" in tests, mirroring production
// (all three sources are always configured there) without claiming every
// test book.
type MockEmptyUniCatClient struct{}

func (m MockEmptyUniCatClient) GetByISBN(
	_ context.Context,
	_ string,
) (*services.UniCatBook, error) {
	return nil, services.ErrNoUniCatBook
}

func (m MockEmptyUniCatClient) Search(
	_ context.Context,
	_ string,
) ([]services.UniCatBook, error) {
	return nil, nil
}

func NewMockEmptyUniCatClient() services.UniCatClient {
	return MockEmptyUniCatClient{}
}
