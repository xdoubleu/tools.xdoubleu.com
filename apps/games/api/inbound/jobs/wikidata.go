package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
	"tools.xdoubleu.com/apps/games/api/internal/services"
)

// WikidataSeriesJobID identifies the Wikidata series sync job.
const WikidataSeriesJobID = "wikidata-series"

// wikidataBatchSize bounds one SPARQL VALUES list.
const wikidataBatchSize = 200

// wikidataStore is the slice of repositories.WikidataRepository the job needs.
type wikidataStore interface {
	SteamAppIDs(ctx context.Context) ([]int, error)
	Upsert(
		ctx context.Context,
		rows []domain.WikidataSeries,
		fetchedAt time.Time,
	) error
}

// WikidataSeriesJob refreshes the series of every owned or wishlisted game.
type WikidataSeriesJob struct {
	store  wikidataStore
	client services.SeriesSource
	now    func() time.Time
}

func NewWikidataSeriesJob(
	store wikidataStore,
	client services.SeriesSource,
) WikidataSeriesJob {
	return WikidataSeriesJob{store: store, client: client, now: time.Now}
}

func (j WikidataSeriesJob) ID() string {
	return WikidataSeriesJobID
}

func (j WikidataSeriesJob) RunEvery() time.Duration {
	const hoursInWeek = 7 * 24
	return hoursInWeek * time.Hour
}

func (j WikidataSeriesJob) Run(ctx context.Context, logger *slog.Logger) error {
	ids, err := j.store.SteamAppIDs(ctx)
	if err != nil {
		return err
	}

	for start := 0; start < len(ids); start += wikidataBatchSize {
		batch := ids[start:min(start+wikidataBatchSize, len(ids))]
		if err = j.syncBatch(ctx, batch); err != nil {
			return fmt.Errorf("wikidata batch at %d: %w", start, err)
		}
	}

	logger.DebugContext(ctx, "synced wikidata series", slog.Int("games", len(ids)))
	return nil
}

// syncBatch stores a row for every id, so games Wikidata doesn't know are
// recorded as looked up.
func (j WikidataSeriesJob) syncBatch(ctx context.Context, batch []int) error {
	found, err := j.client.SeriesBySteamID(ctx, batch)
	if err != nil {
		return err
	}

	rows := make([]domain.WikidataSeries, 0, len(batch))
	for _, id := range batch {
		e := found[id]
		rows = append(rows, domain.WikidataSeries{
			SteamAppID:  id,
			QID:         e.QID,
			SeriesQID:   e.SeriesQID,
			SeriesLabel: e.SeriesLabel,
			Position:    e.Position,
		})
	}
	return j.store.Upsert(ctx, rows, j.now())
}
