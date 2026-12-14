package jobs_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/games/internal/jobs"
	"tools.xdoubleu.com/apps/games/internal/repositories"
	"tools.xdoubleu.com/apps/games/pkg/wikidata"
	"tools.xdoubleu.com/internal/kit/logging"
)

type fakeWikidataStore struct {
	ids       []int
	idsErr    error
	upsertErr error
	upserts   [][]repositories.WikidataSeries
}

func (f *fakeWikidataStore) SteamAppIDs(context.Context) ([]int, error) {
	return f.ids, f.idsErr
}

func (f *fakeWikidataStore) Upsert(
	_ context.Context,
	rows []repositories.WikidataSeries,
	_ time.Time,
) error {
	f.upserts = append(f.upserts, rows)
	return f.upsertErr
}

func newStore(ids []int, idsErr, upsertErr error) *fakeWikidataStore {
	return &fakeWikidataStore{
		ids: ids, idsErr: idsErr, upsertErr: upsertErr, upserts: nil,
	}
}

func newClient(err error) *fakeWikidataClient {
	return &fakeWikidataClient{err: err, batches: nil}
}

type fakeWikidataClient struct {
	err     error
	batches [][]int
}

func (f *fakeWikidataClient) SeriesBySteamID(
	_ context.Context,
	ids []int,
) (map[int]wikidata.Entry, error) {
	f.batches = append(f.batches, ids)
	if f.err != nil {
		return nil, f.err
	}
	return map[int]wikidata.Entry{
		1: {SteamAppID: 1, QID: "Q1", SeriesQID: "Q9", SeriesLabel: "S", Position: "3"},
	}, nil
}

func TestWikidataSeriesJobMeta(t *testing.T) {
	j := jobs.NewWikidataSeriesJob(newStore(nil, nil, nil), newClient(nil))
	assert.Equal(t, jobs.WikidataSeriesJobID, j.ID())
	assert.Equal(t, 7*24*time.Hour, j.RunEvery())
}

func TestWikidataSeriesJobBatchesAndRecordsMisses(t *testing.T) {
	ids := make([]int, 450)
	for i := range ids {
		ids[i] = i + 1
	}
	store := newStore(ids, nil, nil)
	client := newClient(nil)

	err := jobs.NewWikidataSeriesJob(store, client).
		Run(t.Context(), logging.NewNopLogger())
	require.NoError(t, err)

	require.Len(t, client.batches, 3)
	assert.Len(t, client.batches[0], 200)
	assert.Len(t, client.batches[2], 50)
	require.Len(t, store.upserts, 3)
	assert.Equal(t, repositories.WikidataSeries{
		SteamAppID: 1, QID: "Q1", SeriesQID: "Q9", SeriesLabel: "S", Position: "3",
	}, store.upserts[0][0])
	assert.Equal(t, repositories.WikidataSeries{
		SteamAppID: 2, QID: "", SeriesQID: "", SeriesLabel: "", Position: "",
	}, store.upserts[0][1])
}

func TestWikidataSeriesJobErrors(t *testing.T) {
	boom := errors.New("boom")
	log := logging.NewNopLogger()

	err := jobs.NewWikidataSeriesJob(
		newStore(nil, boom, nil), newClient(nil),
	).Run(t.Context(), log)
	require.ErrorIs(t, err, boom)

	err = jobs.NewWikidataSeriesJob(
		newStore([]int{1}, nil, nil), newClient(boom),
	).Run(t.Context(), log)
	require.ErrorIs(t, err, boom)

	err = jobs.NewWikidataSeriesJob(
		newStore([]int{1}, nil, boom), newClient(nil),
	).Run(t.Context(), log)
	require.ErrorIs(t, err, boom)
}
