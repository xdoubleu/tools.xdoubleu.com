package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/internal/models"
	"tools.xdoubleu.com/apps/books/pkg/wikidata"
)

const (
	// wikidataRefreshAfter is how long a Wikidata answer is kept: the refresh is
	// weekly.
	wikidataRefreshAfter = 7 * 24 * time.Hour
	// wikidataISBNBatch is how many ISBNs go into one SPARQL query.
	wikidataISBNBatch = 10
)

// WikidataSeriesStore is the storage the Wikidata series refresh and the
// comparison use.
type WikidataSeriesStore interface {
	ListBooksForWikidataSeries(
		ctx context.Context, staleBefore time.Time, limit int,
	) ([]models.Book, error)
	SetWikidataSeries(
		ctx context.Context,
		bookID uuid.UUID,
		series *models.BookSeries,
	) error
	ListSeriesSources(ctx context.Context, userID string) ([]models.SeriesSources, error)
	GetSeriesSources(ctx context.Context, bookID uuid.UUID) (*models.SeriesSources, error)
}

// WikidataSeriesService records the series Wikidata gives books next to
// Hardcover's, which stays the one shown, and compares the two.
type WikidataSeriesService struct {
	logger   *slog.Logger
	store    WikidataSeriesStore
	wikidata wikidata.Client
	now      func() time.Time
}

func NewWikidataSeriesService(
	logger *slog.Logger,
	store WikidataSeriesStore,
	client wikidata.Client,
) *WikidataSeriesService {
	return &WikidataSeriesService{
		logger: logger, store: store, wikidata: client, now: time.Now,
	}
}

// Refresh looks up to limit books that were never checked, or not within a
// week, on Wikidata: by ISBN-13 in batches, then by title and author for what
// the ISBN missed. A failed lookup leaves the book unchecked. It returns how
// many books got a series.
func (s *WikidataSeriesService) Refresh(ctx context.Context, limit int) (int, error) {
	if s.wikidata == nil {
		return 0, nil
	}
	books, err := s.store.ListBooksForWikidataSeries(
		ctx, s.now().Add(-wikidataRefreshAfter), limit,
	)
	if err != nil {
		return 0, err
	}

	byISBN, errs := s.lookupISBNs(ctx, books)

	found := 0
	for _, book := range books {
		if ctx.Err() != nil {
			break
		}
		series, ok, lookupErr := s.resolve(ctx, book, byISBN)
		if lookupErr != nil {
			errs = append(errs, fmt.Errorf("book %s: %w", book.ID, lookupErr))
			continue
		}
		if !ok {
			continue
		}
		if err = s.store.SetWikidataSeries(ctx, book.ID, series); err != nil {
			errs = append(errs, fmt.Errorf("book %s: set series: %w", book.ID, err))
			continue
		}
		if series != nil {
			found++
		}
	}
	return found, errors.Join(errs...)
}

// lookupISBNs resolves every book's ISBN in batches. A failed batch is
// reported and its books are left for the next run.
func (s *WikidataSeriesService) lookupISBNs(
	ctx context.Context,
	books []models.Book,
) (map[string]wikidata.Series, []error) {
	var isbns []string
	for _, b := range books {
		if b.ISBN13 != nil && *b.ISBN13 != "" {
			isbns = append(isbns, *b.ISBN13)
		}
	}
	out := map[string]wikidata.Series{}
	var errs []error
	for start := 0; start < len(isbns); start += wikidataISBNBatch {
		batch := isbns[start:min(start+wikidataISBNBatch, len(isbns))]
		got, err := s.wikidata.SeriesByISBN13(ctx, batch)
		if err != nil {
			errs = append(errs, fmt.Errorf("isbn batch: %w", err))
			for _, isbn := range batch {
				out[isbn] = failedLookup
			}
			continue
		}
		for isbn, series := range got {
			out[isbn] = series
		}
	}
	return out, errs
}

// failedLookup marks an ISBN whose batch failed, so its book isn't checked.
//
//nolint:gochecknoglobals // sentinel
var failedLookup = wikidata.Series{Name: "\x00failed", Position: nil}

// resolve returns the book's series (nil for none) and ok=false when the book
// must stay unchecked.
func (s *WikidataSeriesService) resolve(
	ctx context.Context,
	book models.Book,
	byISBN map[string]wikidata.Series,
) (*models.BookSeries, bool, error) {
	if book.ISBN13 != nil {
		if found, hit := byISBN[*book.ISBN13]; hit {
			if found.Name == failedLookup.Name {
				return nil, false, nil
			}
			return &models.BookSeries{
				Name:        found.Name,
				Position:    found.Position,
				Total:       nil,
				PositionEnd: nil,
			}, true, nil
		}
	}
	if len(book.Authors) == 0 {
		return nil, true, nil
	}
	found, err := s.wikidata.SeriesByTitleAuthor(ctx, book.Title, book.Authors[0])
	if err != nil || found == nil {
		return nil, err == nil, err
	}
	return &models.BookSeries{
		Name:        found.Name,
		Position:    found.Position,
		Total:       nil,
		PositionEnd: nil,
	}, true, nil
}

// SourceWikidata names Wikidata among a book's sources. It only supplies a
// series, so it can be shown but never applied.
const SourceWikidata = "wikidata"

// BookProposal returns the series Wikidata gave the book as a source
// candidate, or nil when it has none.
func (s *WikidataSeriesService) BookProposal(
	ctx context.Context,
	bookID uuid.UUID,
) (*SourceProposal, error) {
	b, err := s.store.GetSeriesSources(ctx, bookID)
	if err != nil {
		return nil, err
	}
	if b.WikidataName == nil {
		return nil, nil //nolint:nilnil // no series is not an error
	}
	p := SourceProposal{ //nolint:exhaustruct // series-only candidate
		Source:         SourceWikidata,
		Title:          b.Title,
		Authors:        b.Authors,
		SeriesName:     *b.WikidataName,
		SeriesPosition: b.WikidataPosition,
	}
	if b.ISBN13 != nil {
		p.ISBN13 = *b.ISBN13
	}
	return &p, nil
}

// Comparison buckets for SeriesComparison.
const (
	ComparisonAgree         = "agree"
	ComparisonDisagree      = "disagree"
	ComparisonHardcoverOnly = "hardcover_only"
	ComparisonWikidataOnly  = "wikidata_only"
)

// SeriesComparison is a user's books bucketed by how the two sources' series
// compare. Books with no series in either source are left out.
type SeriesComparison struct {
	Agree         []models.SeriesSources
	Disagree      []models.SeriesSources
	HardcoverOnly []models.SeriesSources
	WikidataOnly  []models.SeriesSources
	// Unchecked counts books Wikidata wasn't asked about yet.
	Unchecked int
}

// CompareSeriesSources buckets the user's books. Series agree when their
// names match ignoring case, punctuation, a leading "the" and a trailing
// "series".
func (s *WikidataSeriesService) CompareSeriesSources(
	ctx context.Context,
	userID string,
) (*SeriesComparison, error) {
	books, err := s.store.ListSeriesSources(ctx, userID)
	if err != nil {
		return nil, err
	}
	var out SeriesComparison
	for _, b := range books {
		if b.WikidataCheckedAt == nil {
			out.Unchecked++
		}
		switch {
		case b.HardcoverName == nil && b.WikidataName == nil:
		case b.WikidataName == nil:
			out.HardcoverOnly = append(out.HardcoverOnly, b)
		case b.HardcoverName == nil:
			out.WikidataOnly = append(out.WikidataOnly, b)
		case sameSeriesName(*b.HardcoverName, *b.WikidataName) ||
			normalizeSeriesName(*b.HardcoverName) == normalizeSeriesName(*b.WikidataName):
			out.Agree = append(out.Agree, b)
		default:
			out.Disagree = append(out.Disagree, b)
		}
	}
	return &out, nil
}

func normalizeSeriesName(s string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			sb.WriteRune(r)
		} else if sb.Len() > 0 {
			sb.WriteRune(' ')
		}
	}
	words := strings.Fields(sb.String())
	if len(words) > 1 && words[0] == "the" {
		words = words[1:]
	}
	if len(words) > 1 && words[len(words)-1] == "series" {
		words = words[:len(words)-1]
	}
	return strings.Join(words, " ")
}
