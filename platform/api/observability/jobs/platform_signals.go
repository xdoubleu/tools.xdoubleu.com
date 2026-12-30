package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"tools.xdoubleu.com/kit/api/database"
	essentialogger "tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/domain"
)

// Platform-data gauges, refreshed on a timer from the platform's global tables.
// External GitHub/Sentry issue signals moved to the Alerts app.
//
//nolint:gochecknoglobals //Prometheus collectors are process-wide by design
var (
	r2OrphanedObjects = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "r2_orphaned_objects",
		Help: "Orphaned R2 storage objects in the latest storage snapshot.",
	})
	r2StorageBytes = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "r2_storage_bytes",
		Help: "Total R2 storage size in bytes from the latest storage snapshot.",
	})
	postgresSchemaSizeBytes = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "postgres_schema_size_bytes",
		Help: "On-disk size of each database schema in bytes. postgres_exporter " +
			"only exposes per-database size, so this is the per-schema breakdown.",
	}, []string{"schema"})
	transactionP95Seconds = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "transaction_p95_seconds",
		Help: "Average daily p95 of each regressing Sentry transaction, by " +
			"window: recent (last 7 days) or prior (the 7 before). Only " +
			"transactions get_slow_transactions lists as trending are set.",
	}, []string{"project", "transaction", "window"})
)

const millisPerSecond = 1000

type latestStorageSnapshotGetter interface {
	Latest(ctx context.Context) (*domain.StorageSnapshot, error)
}

type schemaSizer interface {
	SchemaSizes(ctx context.Context) ([]domain.SchemaStats, error)
}

type latencyTrendsGetter interface {
	Trends(ctx context.Context) ([]domain.TransactionTrend, error)
}

// runEvery is the shared poll interval of this package's timer jobs.
const runEvery = 5 * time.Minute

// PlatformSignalsJob refreshes gauges that read the platform's global tables.
// The external GitHub and Sentry signals live in apps/alerts now.
type PlatformSignalsJob struct {
	storageSnapshot latestStorageSnapshotGetter
	schemaSizes     schemaSizer
	latencyTrends   latencyTrendsGetter
}

func NewPlatformSignalsJob(
	storageSnapshot latestStorageSnapshotGetter,
	schemaSizes schemaSizer,
	latencyTrends latencyTrendsGetter,
) *PlatformSignalsJob {
	return &PlatformSignalsJob{
		storageSnapshot: storageSnapshot,
		schemaSizes:     schemaSizes,
		latencyTrends:   latencyTrends,
	}
}

func (j *PlatformSignalsJob) ID() string {
	return "collect-platform-signals"
}

// RunEvery returns the shared runEvery.
func (j *PlatformSignalsJob) RunEvery() time.Duration {
	return runEvery
}

func (j *PlatformSignalsJob) Run(
	ctx context.Context,
	logger *slog.Logger,
) error {
	j.collectStorage(ctx, logger)
	j.collectSchemaSizes(ctx, logger)
	j.collectLatencyTrends(ctx, logger)
	return nil
}

func (j *PlatformSignalsJob) collectStorage(
	ctx context.Context,
	logger *slog.Logger,
) {
	snap, err := j.storageSnapshot.Latest(ctx)
	if errors.Is(err, database.ErrResourceNotFound) {
		return
	}
	if err != nil {
		logger.ErrorContext(ctx,
			"issue-signal-collector: failed to load storage snapshot",
			essentialogger.ErrAttr(err))
		return
	}
	r2OrphanedObjects.Set(float64(snap.OrphanCount))
	r2StorageBytes.Set(float64(snap.TotalSizeBytes))
}

func (j *PlatformSignalsJob) collectSchemaSizes(
	ctx context.Context,
	logger *slog.Logger,
) {
	sizes, err := j.schemaSizes.SchemaSizes(ctx)
	if err != nil {
		logger.ErrorContext(ctx,
			"issue-signal-collector: failed to load schema sizes",
			essentialogger.ErrAttr(err))
		return
	}
	postgresSchemaSizeBytes.Reset()
	for _, s := range sizes {
		postgresSchemaSizeBytes.WithLabelValues(s.Name).Set(float64(s.SizeBytes))
	}
}

// collectLatencyTrends sets transaction_p95_seconds, which feeds Grafana's
// TransactionLatencyRegression. A fetch error leaves the gauge untouched.
func (j *PlatformSignalsJob) collectLatencyTrends(
	ctx context.Context,
	logger *slog.Logger,
) {
	trends, err := j.latencyTrends.Trends(ctx)
	if err != nil {
		logger.ErrorContext(ctx,
			"issue-signal-collector: failed to load transaction latency trends",
			essentialogger.ErrAttr(err))
		return
	}
	transactionP95Seconds.Reset()
	for _, t := range trends {
		transactionP95Seconds.WithLabelValues(t.Project, t.Transaction, "recent").
			Set(t.RecentAvgP95Ms / millisPerSecond)
		transactionP95Seconds.WithLabelValues(t.Project, t.Transaction, "prior").
			Set(t.PriorAvgP95Ms / millisPerSecond)
	}
}
