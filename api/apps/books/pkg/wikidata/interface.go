// Package wikidata looks book series up on Wikidata (CC0) through its SPARQL
// endpoint. It only reads; nothing is written to Wikidata.
package wikidata

import "context"

// Series is a literary series a book belongs to.
type Series struct {
	Name string
	// Position is the series ordinal (P1545); nil when Wikidata has none or
	// it isn't a number.
	Position *float64
}

// Client is the read-only slice of Wikidata used for series.
type Client interface {
	// SeriesByISBN13 resolves ISBN-13s (digits only) to the series of their
	// edition or work. ISBNs with no literary series are absent.
	SeriesByISBN13(ctx context.Context, isbns []string) (map[string]Series, error)
	// SeriesByTitleAuthor finds a work by its English label and author label.
	// It returns nil, nil when there is no match.
	SeriesByTitleAuthor(ctx context.Context, title, author string) (*Series, error)
}
