package jobs

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/platform/api/progressws"
)

// ResyncMetadataJob scans the catalog against UniCat and Hardcover and stores
// proposals for the admin wizard, reporting progress over the progress
// WebSocket, and logs a report. StartResync Arms it and force-runs
// it; an unarmed tick runs the weekly scan inside its window. Of book metadata
// it only fills an empty series.
type ResyncMetadataJob struct {
	scan ResyncScanner
	ws   *progressws.Service
	now  func() time.Time

	lastRun time.Time // last scheduled run, guarded by mu

	armed   atomic.Bool
	force   atomic.Bool
	running atomic.Bool

	mu     sync.Mutex
	cancel context.CancelFunc
}

// ResyncScanner runs one catalog scan.
type ResyncScanner interface {
	ScanResync(
		ctx context.Context,
		logger *slog.Logger,
		onProgress func(processed, total int),
		force bool,
	) (services.ResyncReport, error)
}

const (
	// The scheduled scan runs on Sunday between these UTC hours; the job ticks
	// hourly and runs at most once per scheduledGap.
	scheduleHourFrom = 2
	scheduleHourTo   = 8
	scheduledGap     = 6 * 24 * time.Hour
)

func NewResyncMetadataJob(
	books *services.BookService,
	ws *progressws.Service,
) *ResyncMetadataJob {
	var scan ResyncScanner
	if books != nil {
		scan = books
	}
	return NewResyncMetadataJobFor(scan, ws)
}

// NewResyncMetadataJobFor builds the job around any scanner.
func NewResyncMetadataJobFor(
	scan ResyncScanner,
	ws *progressws.Service,
) *ResyncMetadataJob {
	//nolint:exhaustruct //armed + running are atomic.Bool; zero value = false
	return &ResyncMetadataJob{scan: scan, ws: ws, now: time.Now}
}

// SetClock replaces the clock the weekly window is read from.
func (j *ResyncMetadataJob) SetClock(now func() time.Time) {
	j.now = now
}

// RunEvery ticks hourly; Run only scans inside the weekly window.
func (j *ResyncMetadataJob) RunEvery() time.Duration {
	return time.Hour
}

// scheduledDue reports whether this unarmed tick is the weekly run, and marks
// it taken.
func (j *ResyncMetadataJob) scheduledDue() bool {
	now := j.now().UTC()
	if now.Weekday() != time.Sunday ||
		now.Hour() < scheduleHourFrom || now.Hour() >= scheduleHourTo {
		return false
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if now.Sub(j.lastRun) < scheduledGap {
		return false
	}
	j.lastRun = now
	return true
}

func (j *ResyncMetadataJob) ID() string {
	return "resync-books"
}

// RunDeadline allows a forced scan of the whole catalog through the
// rate-limited sources.
func (j *ResyncMetadataJob) RunDeadline() time.Duration {
	const resyncDeadline = 2 * time.Hour
	return resyncDeadline
}

// Arm makes the next Run scan the whole catalog; force bypasses the
// skip-if-known cache.
func (j *ResyncMetadataJob) Arm(force bool) {
	j.armed.Store(true)
	j.force.Store(force)
}

// Cancel stops an in-progress scan, if any.
func (j *ResyncMetadataJob) Cancel() {
	j.mu.Lock()
	cancel := j.cancel
	j.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (j *ResyncMetadataJob) Run(parent context.Context, logger *slog.Logger) error {
	armed := j.armed.Swap(false)
	if !armed && !j.scheduledDue() {
		return nil
	}

	if !j.running.CompareAndSwap(false, true) {
		return nil
	}
	defer j.running.Store(false)

	ctx, cancel := context.WithCancel(parent)
	j.mu.Lock()
	j.cancel = cancel
	j.mu.Unlock()
	defer func() {
		j.mu.Lock()
		j.cancel = nil
		j.mu.Unlock()
		cancel()
	}()

	force := armed && j.force.Swap(false)

	var onProgress func(int, int)
	if j.ws != nil {
		id := j.ID()
		onProgress = func(processed, total int) {
			j.ws.UpdateProgress(id, processed, total)
		}
	}

	report, err := j.scan.ScanResync(ctx, logger, onProgress, force)
	logger.InfoContext(ctx, "checked the catalogue",
		slog.String("report", report.Text()))
	return err
}
