package jobs

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/kit/api/database"
	"tools.xdoubleu.com/platform/api/domain"
)

type stubStorageGetter struct {
	snap *domain.StorageSnapshot
	err  error
}

func (s stubStorageGetter) Latest(
	_ context.Context,
) (*domain.StorageSnapshot, error) {
	return s.snap, s.err
}

type stubSchemaSizer struct {
	sizes []domain.SchemaStats
	err   error
}

func (s stubSchemaSizer) SchemaSizes(
	_ context.Context,
) ([]domain.SchemaStats, error) {
	return s.sizes, s.err
}

type stubLatencyTrends struct {
	trends []domain.TransactionTrend
	err    error
}

func (s stubLatencyTrends) Trends(
	_ context.Context,
) ([]domain.TransactionTrend, error) {
	return s.trends, s.err
}

func loggerWithBuf() (*slog.Logger, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	return slog.New(slog.NewTextHandler(buf, nil)), buf
}

func resetGauges() {
	r2OrphanedObjects.Set(0)
	r2StorageBytes.Set(0)
	postgresSchemaSizeBytes.Reset()
	transactionP95Seconds.Reset()
}

func TestPlatformSignalsJobIDAndRunEvery(t *testing.T) {
	job := NewPlatformSignalsJob(
		stubStorageGetter{snap: nil, err: database.ErrResourceNotFound},
		stubSchemaSizer{sizes: nil, err: nil},
		stubLatencyTrends{trends: nil, err: nil},
	)
	assert.Equal(t, "collect-platform-signals", job.ID())
	assert.Positive(t, job.RunEvery())
}

func TestPlatformSignalsJobConnectedSetsGauges(t *testing.T) {
	resetGauges()
	job := NewPlatformSignalsJob(
		stubStorageGetter{
			//nolint:exhaustruct //only OrphanCount/TotalSizeBytes are read
			snap: &domain.StorageSnapshot{OrphanCount: 7, TotalSizeBytes: 123456},
			err:  nil,
		},
		stubSchemaSizer{
			sizes: []domain.SchemaStats{
				{Name: "books", SizeBytes: 5000, TableCount: 4},
				{Name: "games", SizeBytes: 2000, TableCount: 3},
			},
			err: nil,
		},
		stubLatencyTrends{trends: nil, err: nil},
	)

	logger, _ := loggerWithBuf()
	require.NoError(t, job.Run(t.Context(), logger))

	assert.InDelta(t, 7.0, testutil.ToFloat64(r2OrphanedObjects), 0)
	assert.InDelta(t, 123456.0, testutil.ToFloat64(r2StorageBytes), 0)
	assert.InDelta(t, 5000.0, testutil.ToFloat64(
		postgresSchemaSizeBytes.WithLabelValues("books")), 0)
	assert.InDelta(t, 2000.0, testutil.ToFloat64(
		postgresSchemaSizeBytes.WithLabelValues("games")), 0)
}

func TestPlatformSignalsJobEmptyStorageLeavesGaugesUntouched(t *testing.T) {
	resetGauges()
	r2OrphanedObjects.Set(33)
	r2StorageBytes.Set(44)

	job := NewPlatformSignalsJob(
		stubStorageGetter{snap: nil, err: database.ErrResourceNotFound},
		stubSchemaSizer{sizes: nil, err: nil},
		stubLatencyTrends{trends: nil, err: nil},
	)
	logger, _ := loggerWithBuf()
	require.NoError(t, job.Run(t.Context(), logger))

	assert.InDelta(t, 33.0, testutil.ToFloat64(r2OrphanedObjects), 0)
	assert.InDelta(t, 44.0, testutil.ToFloat64(r2StorageBytes), 0)
}

func TestPlatformSignalsJobLatencyTrends(t *testing.T) {
	resetGauges()
	// A transaction that stopped regressing must not keep a stale value.
	transactionP95Seconds.WithLabelValues("tools-api", "recovered", "recent").Set(9)

	job := NewPlatformSignalsJob(
		stubStorageGetter{snap: nil, err: database.ErrResourceNotFound},
		stubSchemaSizer{sizes: nil, err: nil},
		stubLatencyTrends{
			trends: []domain.TransactionTrend{{
				Transaction:    "poll-feeds",
				Project:        "tools-api",
				PriorAvgP95Ms:  4500,
				RecentAvgP95Ms: 16000,
				PctChange:      2.56,
			}},
			err: nil,
		},
	)

	logger, _ := loggerWithBuf()
	require.NoError(t, job.Run(t.Context(), logger))

	assert.InDelta(t, 16.0, testutil.ToFloat64(
		transactionP95Seconds.WithLabelValues("tools-api", "poll-feeds", "recent")),
		1e-9)
	assert.InDelta(t, 4.5, testutil.ToFloat64(
		transactionP95Seconds.WithLabelValues("tools-api", "poll-feeds", "prior")),
		1e-9)
	assert.Equal(t, 2, testutil.CollectAndCount(transactionP95Seconds))
}

func TestPlatformSignalsJobLatencyTrendsErrorKeepsGauge(t *testing.T) {
	resetGauges()
	transactionP95Seconds.WithLabelValues("tools-api", "poll-feeds", "recent").Set(16)

	job := NewPlatformSignalsJob(
		stubStorageGetter{snap: nil, err: database.ErrResourceNotFound},
		stubSchemaSizer{sizes: nil, err: nil},
		stubLatencyTrends{trends: nil, err: errors.New("boom")},
	)

	logger, buf := loggerWithBuf()
	require.NoError(t, job.Run(t.Context(), logger))

	assert.InDelta(t, 16.0, testutil.ToFloat64(
		transactionP95Seconds.WithLabelValues("tools-api", "poll-feeds", "recent")), 0)
	assert.Contains(t, buf.String(), "failed to load transaction latency trends")
}

func TestPlatformSignalsJobErrorsAreLoggedNotFatal(t *testing.T) {
	resetGauges()
	boom := errors.New("upstream down")
	job := NewPlatformSignalsJob(
		stubStorageGetter{snap: nil, err: boom},
		stubSchemaSizer{sizes: nil, err: boom},
		stubLatencyTrends{trends: nil, err: boom},
	)

	logger, buf := loggerWithBuf()
	require.NoError(t, job.Run(t.Context(), logger))
	assert.Contains(t, buf.String(), "issue-signal-collector")
}
