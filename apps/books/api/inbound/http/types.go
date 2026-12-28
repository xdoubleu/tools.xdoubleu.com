package http

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"slices"
	"strings"
	"time"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
)

// Series places a book in a series.
type Series struct {
	Name     string   `json:"name"`
	Position *float64 `json:"position,omitempty"`
	// The last volume that an omnibus covers.
	PositionEnd *float64 `json:"positionEnd,omitempty"`
	Total       *int     `json:"total,omitempty"`
}

// CatalogBook is a book as everyone sees it.
type CatalogBook struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Authors []string `json:"authors"          nullable:"false"`
	ISBN13  string   `json:"isbn13,omitempty"`
	// Where the cover is, on this same address.
	Cover       string `json:"cover,omitempty"`
	Description string `json:"description,omitempty"`
	PageCount   int    `json:"pageCount,omitempty"`
	SourceURL   string `json:"sourceUrl,omitempty"`
	// Whether this is an article that can be read in the app.
	HasContent bool    `json:"hasContent"`
	Series     *Series `json:"series,omitempty"`
}

// Suggestion says which file reads best.
type Suggestion struct {
	Format  string `json:"format"`
	Figures int    `json:"figures"`
	Pages   int    `json:"pages"`
}

// Book is a book in someone's library.
type Book struct {
	// The ID of the library entry; changes go by that of the book itself.
	ID             string            `json:"id"`
	Book           CatalogBook       `json:"book"`
	Status         string            `json:"status"`
	Tags           []string          `json:"tags"                     nullable:"false"`
	Formats        []string          `json:"formats"                  nullable:"false"`
	FileVersions   map[string]string `json:"fileVersions,omitempty"`
	ReadSuggestion *Suggestion       `json:"readSuggestion,omitempty"`
	Rating         int               `json:"rating,omitempty"`
	FinishedAt     []time.Time       `json:"finishedAt"               nullable:"false"`
	// pages or percent.
	ProgressMode    string `json:"progressMode"`
	CurrentPage     int    `json:"currentPage"`
	ProgressPercent int    `json:"progressPercent"`
	// The page count of someone's own printed copy, if it differs.
	PhysicalPageCount int       `json:"physicalPageCount,omitempty"`
	AddedAt           time.Time `json:"addedAt"`
}

// ExternalBook is a book of another site, which may not be in the library yet.
type ExternalBook struct {
	Provider    string   `json:"provider"`
	Title       string   `json:"title"`
	Authors     []string `json:"authors"               nullable:"false"`
	ISBN13      string   `json:"isbn13,omitempty"`
	CoverURL    string   `json:"coverUrl,omitempty"`
	Description string   `json:"description,omitempty"`
	Series      *Series  `json:"series,omitempty"`
}

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

// some makes sure a list is a list, also when it is empty.
func some(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func seriesFrom(s *domain.BookSeries) *Series {
	if s == nil {
		return nil
	}
	return &Series{
		Name: s.Name, Position: s.Position, PositionEnd: s.PositionEnd, Total: s.Total,
	}
}

// coverOf is the address of the cover; it changes with where the cover came from,
// as browsers keep it forever.
func coverOf(b domain.Book) string {
	if deref(b.CoverURL) == "" {
		return ""
	}
	const enough = 4
	sum := sha256.Sum256([]byte(*b.CoverURL))
	return "/books/api/cover/" + b.ID.String() + "?v=" +
		hex.EncodeToString(sum[:enough])
}

func catalogBookFrom(b domain.Book) CatalogBook {
	return CatalogBook{
		ID:          b.ID.String(),
		Title:       b.Title,
		Authors:     some(b.Authors),
		ISBN13:      deref(b.ISBN13),
		Cover:       coverOf(b),
		Description: deref(b.Description),
		PageCount:   deref(b.PageCount),
		SourceURL:   deref(b.SourceURL),
		HasContent:  b.HasContent,
		Series:      seriesFrom(b.Series),
	}
}

// tagsOf derives own-digital from the files there are: the stored tag can be from
// an import, or from a file that is gone.
func tagsOf(ub domain.UserBook) []string {
	tags := slices.DeleteFunc(slices.Clone(some(ub.Tags)), func(tag string) bool {
		return tag == domain.TagOwnDigital
	})
	if len(ub.Formats) > 0 {
		tags = append(tags, domain.TagOwnDigital)
	}
	return tags
}

func bookFrom(ub domain.UserBook) Book {
	finished := ub.FinishedAt
	if finished == nil {
		finished = []time.Time{}
	}
	var suggestion *Suggestion
	if s := ub.ReadSuggestion; s != nil {
		suggestion = &Suggestion{
			Format:  s.Format,
			Figures: s.FigureCount,
			Pages:   s.Pages,
		}
	}
	return Book{
		ID:                ub.ID.String(),
		Book:              catalogBookFrom(deref(ub.Book)),
		Status:            ub.Status,
		Tags:              tagsOf(ub),
		Formats:           some(ub.Formats),
		FileVersions:      ub.FileVersions,
		ReadSuggestion:    suggestion,
		Rating:            int(deref(ub.Rating)),
		FinishedAt:        finished,
		ProgressMode:      ub.ProgressMode,
		CurrentPage:       ub.CurrentPage,
		ProgressPercent:   ub.ProgressPercent,
		PhysicalPageCount: deref(ub.PhysicalPageCount),
		AddedAt:           ub.AddedAt,
	}
}

func externalFrom(p services.SourceProposal) ExternalBook {
	var series *Series
	if p.SeriesName != "" {
		series = &Series{
			Name: p.SeriesName, Position: p.SeriesPosition,
			PositionEnd: nil, Total: p.SeriesTotal,
		}
	}
	return ExternalBook{
		Provider: p.Source, Title: p.Title, Authors: some(p.Authors),
		ISBN13: p.ISBN13, CoverURL: p.CoverURL, Description: p.Description,
		Series: series,
	}
}

func finite(n *float64) bool {
	return n != nil && !math.IsNaN(*n) && !math.IsInf(*n, 0)
}

// seriesOf reads a series from a request. Without a name there is none; a place in
// it that makes no sense is left out.
func seriesOf(in *Series) *domain.BookSeries {
	if in == nil || strings.TrimSpace(in.Name) == "" {
		return nil
	}
	out := &domain.BookSeries{
		Name: strings.TrimSpace(in.Name), Position: nil, PositionEnd: nil,
		Total: in.Total,
	}
	if finite(in.Position) && *in.Position >= 0 {
		out.Position = in.Position
		if finite(in.PositionEnd) && *in.PositionEnd > *in.Position {
			out.PositionEnd = in.PositionEnd
		}
	}
	return out
}
