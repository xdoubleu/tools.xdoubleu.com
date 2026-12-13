package jobs

import (
	"context"
	"log/slog"
	"time"
)

const (
	wikidataSeriesInterval = 6 * time.Hour
	// wikidataSeriesBatch bounds Wikidata queries per run; the rest wait for
	// the next one. Books are re-checked weekly.
	wikidataSeriesBatch = 200
)

type wikidataSeriesRefresher interface {
	Refresh(ctx context.Context, limit int) (int, error)
}

// WikidataSeriesJob looks books up on Wikidata for their series, for the
// comparison with Hardcover.
type WikidataSeriesJob struct {
	series wikidataSeriesRefresher
}

func NewWikidataSeriesJob(series wikidataSeriesRefresher) *WikidataSeriesJob {
	return &WikidataSeriesJob{series: series}
}

func (j *WikidataSeriesJob) ID() string { return "books-wikidata-series" }

func (j *WikidataSeriesJob) RunEvery() time.Duration { return wikidataSeriesInterval }

func (j *WikidataSeriesJob) Run(ctx context.Context, logger *slog.Logger) error {
	n, err := j.series.Refresh(ctx, wikidataSeriesBatch)
	if n > 0 {
		logger.InfoContext(ctx, "found wikidata series", slog.Int("count", n))
	}
	return err
}

// RunDeadline allows a full batch through the rate-limited SPARQL endpoint.
func (j *WikidataSeriesJob) RunDeadline() time.Duration {
	const deadline = 30 * time.Minute
	return deadline
}
