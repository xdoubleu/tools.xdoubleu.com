package jobs

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

const (
	wikidataSeriesInterval = 6 * time.Hour
	// wikidataSeriesBatch bounds Wikidata queries per run; the rest wait for
	// the next one. Books are re-checked weekly.
	wikidataSeriesBatch = 200
	// After wikidataSeriesMaxFailures failed runs in a row the job sleeps for
	// wikidataSeriesPause, so a broken upstream can't raise daily noise.
	wikidataSeriesMaxFailures = 2
	wikidataSeriesPause       = 24 * time.Hour
)

type wikidataSeriesRefresher interface {
	Refresh(ctx context.Context, limit int) (int, error)
}

// WikidataSeriesJob looks books up on Wikidata for their series, for the
// comparison with Hardcover.
type WikidataSeriesJob struct {
	series wikidataSeriesRefresher

	mu         sync.Mutex
	failures   int
	pausedTill time.Time
}

func NewWikidataSeriesJob(series wikidataSeriesRefresher) *WikidataSeriesJob {
	return &WikidataSeriesJob{
		series:     series,
		mu:         sync.Mutex{},
		failures:   0,
		pausedTill: time.Time{},
	}
}

func (j *WikidataSeriesJob) ID() string { return "books-wikidata-series" }

func (j *WikidataSeriesJob) RunEvery() time.Duration { return wikidataSeriesInterval }

func (j *WikidataSeriesJob) Run(ctx context.Context, logger *slog.Logger) error {
	if j.paused() {
		logger.InfoContext(ctx, "wikidata series paused after repeated failures")
		return nil
	}
	n, err := j.series.Refresh(ctx, wikidataSeriesBatch)
	if n > 0 {
		logger.InfoContext(ctx, "found wikidata series", slog.Int("count", n))
	}
	j.record(err)
	return err
}

func (j *WikidataSeriesJob) paused() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return time.Now().Before(j.pausedTill)
}

func (j *WikidataSeriesJob) record(err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if err == nil {
		j.failures = 0
		return
	}
	j.failures++
	if j.failures >= wikidataSeriesMaxFailures {
		j.failures = 0
		j.pausedTill = time.Now().Add(wikidataSeriesPause)
	}
}

// RunDeadline allows a full batch through the rate-limited SPARQL endpoint.
func (j *WikidataSeriesJob) RunDeadline() time.Duration {
	const deadline = 30 * time.Minute
	return deadline
}
