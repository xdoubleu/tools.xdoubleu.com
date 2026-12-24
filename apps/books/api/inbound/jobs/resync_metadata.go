package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/apps/internal/progressws"
	"tools.xdoubleu.com/internal/platform/mailer"
	"tools.xdoubleu.com/internal/platform/notifications"
)

// ResyncMetadataJob scans the catalog against UniCat and Hardcover and stores
// proposals for the admin wizard, reporting progress over the progress
// WebSocket, then mails the admin a report. StartResync Arms it and force-runs
// it; an unarmed tick runs the weekly scan inside its window. Of book metadata
// it only fills an empty series.
type ResyncMetadataJob struct {
	scan ResyncScanner
	ws   *progressws.Service
	now  func() time.Time

	mail    ReportMailer
	webURL  string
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

// ReportMailer queues an email to the admin.
type ReportMailer interface {
	EnqueueEmail(subject, body string, onResult notifications.OnResult)
}

const (
	// The scheduled scan runs on Sunday between these UTC hours; the job ticks
	// hourly and runs at most once per scheduledGap.
	scheduleHourFrom = 2
	scheduleHourTo   = 8
	scheduledGap     = 6 * 24 * time.Hour
	maxReportErrors  = 5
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

// SetReporter mails each finished run's report; webURL is the web app's base
// URL, for the link to the wizard.
func (j *ResyncMetadataJob) SetReporter(mail ReportMailer, webURL string) {
	j.mail = mail
	j.webURL = webURL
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
	if report.Proposals > 0 {
		logger.InfoContext(ctx, "flagged books with resync differences",
			slog.Int("count", report.Proposals),
		)
	}

	// A cancel from the wizard is the admin's own doing: no mail.
	if ctx.Err() != nil && parent.Err() == nil {
		return err
	}
	j.sendReport(parent, report, err)
	return err
}

// sendReport mails the outcome; a clean run that changed nothing gets one line.
func (j *ResyncMetadataJob) sendReport(
	ctx context.Context,
	report services.ResyncReport,
	runErr error,
) {
	if j.mail == nil {
		return
	}
	subject, body := ResyncReportMail(report, runErr, ctx.Err(), j.webURL)
	j.mail.EnqueueEmail(subject, body, func(_ context.Context, err error) error {
		if errors.Is(err, mailer.ErrNotConfigured) {
			return nil
		}
		return err
	})
}

// ResyncReportMail builds the report mail from a run's result: runErr is what
// the scan returned and ctxErr the run context's error (a deadline hit).
func ResyncReportMail(
	report services.ResyncReport,
	runErr, ctxErr error,
	webURL string,
) (string, string) {
	link := strings.TrimRight(webURL, "/") + "/books/admin"
	var status string
	switch {
	case errors.Is(ctxErr, context.DeadlineExceeded):
		status = "hit its deadline before scanning every book"
	case runErr != nil && report.Books == 0:
		status = "failed"
	case runErr != nil:
		status = "finished with errors"
	default:
		status = "finished"
	}
	subject := "[Books] Metadata resync " + status

	if runErr == nil && ctxErr == nil && !report.Changed() {
		return subject, fmt.Sprintf(
			"Metadata resync finished: %d books scanned, nothing to review.",
			report.Books,
		)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "The metadata resync %s.\n\n", status)
	if report.Books > 0 {
		b.WriteString(report.Text())
	}
	if runErr != nil {
		lines := strings.Split(runErr.Error(), "\n")
		if len(lines) > maxReportErrors {
			lines = append(lines[:maxReportErrors],
				fmt.Sprintf("… and %d more", len(lines)-maxReportErrors))
		}
		fmt.Fprintf(&b, "\nErrors:\n%s\n", strings.Join(lines, "\n"))
	}
	fmt.Fprintf(&b, "\nReview the proposals: %s\n", link)
	return subject, b.String()
}
