package services

import (
	"context"
)

// SeriesLookup is the read-only slice of Wikidata used for series.
type SeriesLookup interface {
	// SeriesByISBN13 resolves ISBN-13s (digits only) to the series of their
	// edition or work. ISBNs with no literary series are absent.
	SeriesByISBN13(ctx context.Context, isbns []string) (map[string]SeriesClaim, error)
	// SeriesByTitleAuthor finds a work by its English label and author label.
	// It returns nil, nil when there is no match.
	SeriesByTitleAuthor(ctx context.Context, title, author string) (*SeriesClaim, error)
}

// SeriesClaim is a literary series a book belongs to.
type SeriesClaim struct {
	Name string
	// Position is the series ordinal (P1545); nil when Wikidata has none or
	// it isn't a number.
	Position *float64
}
