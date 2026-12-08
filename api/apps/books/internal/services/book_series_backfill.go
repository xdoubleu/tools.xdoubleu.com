package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/internal/models"
	"tools.xdoubleu.com/apps/books/pkg/hardcover"
)

// SeriesBackfillStore is the storage BackfillSeries reads and writes.
type SeriesBackfillStore interface {
	ListBooksForSeriesBackfill(ctx context.Context, limit int) ([]models.Book, error)
	MarkSeriesChecked(ctx context.Context, bookID uuid.UUID) error
	SetBookSeries(ctx context.Context, bookID uuid.UUID, series *models.BookSeries) error
}

// BackfillSeries looks up to limit unchecked books on Hardcover by ISBN and
// stores their series, so books added before series existed gain one without an
// admin resync. A book Hardcover doesn't know, or places in no series, is marked
// checked; a failed lookup stays unchecked for the next run. It returns how many
// books got a series.
func (s *BookService) BackfillSeries(ctx context.Context, limit int) (int, error) {
	if s.hardcover == nil || s.seriesBackfill == nil {
		return 0, nil
	}
	books, err := s.seriesBackfill.ListBooksForSeriesBackfill(ctx, limit)
	if err != nil {
		return 0, err
	}

	filled := 0
	var errs []error
	for _, book := range books {
		if ctx.Err() != nil {
			break
		}
		series, lookupErr := s.hardcoverSeriesByISBN(ctx, *book.ISBN13, book.Title)
		if lookupErr != nil {
			errs = append(errs, fmt.Errorf("book %s: %w", book.ID, lookupErr))
			continue
		}
		if series != nil {
			if err = s.seriesBackfill.SetBookSeries(ctx, book.ID, series); err != nil {
				errs = append(errs, fmt.Errorf("book %s: set series: %w", book.ID, err))
				continue
			}
			filled++
		}
		if err = s.seriesBackfill.MarkSeriesChecked(ctx, book.ID); err != nil {
			errs = append(errs, fmt.Errorf("book %s: mark checked: %w", book.ID, err))
		}
	}
	return filled, errors.Join(errs...)
}

// hardcoverSeriesByISBN returns nil, nil when Hardcover has no such book or the
// book is in no series.
func (s *BookService) hardcoverSeriesByISBN(
	ctx context.Context,
	isbn string,
	title string,
) (*models.BookSeries, error) {
	detail, err := s.hardcover.GetByISBN(ctx, isbn)
	if errors.Is(err, hardcover.ErrNotFound) {
		return nil, nil //nolint:nilnil // not found means no series
	}
	if err != nil {
		return nil, err
	}
	var p SourceProposal
	p.setSeries(hcSeries(detail.Series))
	p.setSeriesAlts(detail.SeriesAlts)
	_, hint := splitSeriesTitle(title)
	return chooseSeries(p, hint), nil
}
