package jobs

import (
	"context"
	"log/slog"
	"time"
)

const (
	seriesBackfillInterval = time.Hour
	// seriesBackfillBatch bounds Hardcover calls per run; the rest wait for the
	// next one.
	seriesBackfillBatch = 100
)

// seriesBackfiller fills series on books that predate series support.
type seriesBackfiller interface {
	BackfillSeries(ctx context.Context, limit int) (int, error)
}

// SeriesBackfillJob looks unchecked books up on Hardcover for their series.
type SeriesBackfillJob struct {
	books seriesBackfiller
}

func NewSeriesBackfillJob(books seriesBackfiller) *SeriesBackfillJob {
	return &SeriesBackfillJob{books: books}
}

func (j *SeriesBackfillJob) ID() string { return "books-series-backfill" }

func (j *SeriesBackfillJob) RunEvery() time.Duration { return seriesBackfillInterval }

func (j *SeriesBackfillJob) Run(ctx context.Context, logger *slog.Logger) error {
	n, err := j.books.BackfillSeries(ctx, seriesBackfillBatch)
	if n > 0 {
		logger.InfoContext(ctx, "backfilled book series", slog.Int("count", n))
	}
	return err
}

// RunDeadline allows a full batch through the rate-limited Hardcover API.
func (j *SeriesBackfillJob) RunDeadline() time.Duration {
	const deadline = 30 * time.Minute
	return deadline
}
