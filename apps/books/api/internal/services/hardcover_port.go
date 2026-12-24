package services

import (
	"context"
	"errors"
)

// HardcoverClient is the subset of Hardcover's Hasura GraphQL API
// (https://api.hardcover.app/v1/graphql) used for metadata. No daily quota,
// a 1 req/s ceiling enforced client-side. Requires a Bearer JWT API key that
// expires roughly yearly.
type HardcoverClient interface {
	// Search takes a buildSearchQuery-style query but searches by title only;
	// author disambiguation is the caller's. Returns up to searchLimit results.
	Search(ctx context.Context, query string) ([]HardcoverBook, error)
	// GetByISBN returns the single best-matching edition for the given ISBN-13.
	// Returns ErrNotFound when Hardcover has no matching edition.
	GetByISBN(ctx context.Context, isbn string) (*HardcoverBook, error)
	// GetSeries returns the series with exactly this name, or ErrNotFound.
	GetSeries(ctx context.Context, name string) (*HardcoverSeries, error)
}

// HardcoverBook is the normalised Hardcover result, shaped like the other
// providers' ExternalBook.
type HardcoverBook struct {
	Title    string
	Authors  []string
	ISBN13   *string
	CoverURL *string
	// Description may contain Markdown/HTML.
	Description *string
	PageCount   *int
	// Series is nil when Hardcover places the book in none.
	Series *HardcoverSeriesRef
	// SeriesAlts is every series the book is in, Series first, so callers can
	// prefer one a title hints at.
	SeriesAlts []HardcoverSeriesRef
	// Readers is how many Hardcover users shelved the book; only Search sets
	// it.
	Readers *int
}

// SetSeries records the ranked series: the best one and all of them.
func (b *HardcoverBook) SetSeries(refs []HardcoverSeriesRef) {
	if len(refs) == 0 {
		return
	}
	b.Series = &refs[0]
	b.SeriesAlts = refs
}

// HardcoverSeriesRef is a book's place in a series. Position is nil for an unordered
// entry; Total is the series' main-volume count, when known.
type HardcoverSeriesRef struct {
	Name     string
	Position *float64
	Total    *int
}

// HardcoverSeries is one series' volumes, one per position, in position order.
type HardcoverSeries struct {
	Name  string
	Total *int
	Books []HardcoverSeriesBook
}

// HardcoverSeriesBook is one volume of a Series.
type HardcoverSeriesBook struct {
	Position float64
	Book     HardcoverBook
}

// ErrNoHardcoverBook is returned by GetByISBN when no edition matches the given ISBN,
// and by GetSeries when no series has the name.
var ErrNoHardcoverBook = errors.New("hardcover: book not found")
