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
	ApplySeriesBackfill(
		ctx context.Context,
		series map[uuid.UUID]*models.BookSeries,
		checked []uuid.UUID,
	) error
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

	found := map[uuid.UUID]*models.BookSeries{}
	checked := make([]uuid.UUID, 0, len(books))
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
			found[book.ID] = series
		}
		checked = append(checked, book.ID)
	}
	// Written even when ctx expired mid-run, so the lookups already paid for stick.
	writeCtx := context.WithoutCancel(ctx)
	if err = s.seriesBackfill.ApplySeriesBackfill(writeCtx, found, checked); err != nil {
		errs = append(errs, fmt.Errorf("apply backfill: %w", err))
		return 0, errors.Join(errs...)
	}
	return len(found), errors.Join(errs...)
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
