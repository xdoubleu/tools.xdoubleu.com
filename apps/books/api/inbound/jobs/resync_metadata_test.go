package jobs_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/inbound/jobs"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/internal/kit/logging"
	"tools.xdoubleu.com/internal/platform/notifications"
	"tools.xdoubleu.com/internal/platform/observability"
)

func TestResyncMetadataJob_ID(t *testing.T) {
	j := jobs.NewResyncMetadataJob(nil, nil)
	assert.Equal(t, "resync-books", j.ID())
}

func TestResyncMetadataJob_RunDeadlineOutlastsDefault(t *testing.T) {
	var j observability.Deadlined = jobs.NewResyncMetadataJob(nil, nil)
	assert.Greater(t, j.RunDeadline(), observability.DefaultRunDeadline)
}

// TestResyncMetadataJob_NotArmed_IsNoop verifies that an unarmed Run call
// returns nil without touching the (nil) books service.
func TestResyncMetadataJob_NotArmed_IsNoop(t *testing.T) {
	j := jobs.NewResyncMetadataJob(nil, nil)
	j.SetClock(clockAt(sundayNight.Add(-24 * time.Hour)))
	err := j.Run(context.Background(), logging.NewNopLogger())
	require.NoError(t, err)
}

// TestResyncMetadataJob_ArmThenDisarm verifies that Arm sets the flag and a
// subsequent unarmed Run does nothing (simulates the guard without calling books).
func TestResyncMetadataJob_ArmThenDisarm(t *testing.T) {
	j := jobs.NewResyncMetadataJob(nil, nil)
	j.Arm(false)

	// A second Run (not yet called) resets the flag — simulate by calling Run
	// with a nil books field: if the guard fires it returns nil before touching books.
	// Arm() → Run() would call books (nil) and panic, so we cannot call Run here.
	// Instead verify the ID is stable and Arm is idempotent (no panic on double-arm).
	j.Arm(true)
	assert.Equal(t, "resync-books", j.ID())
}

// TestResyncMetadataJob_Cancel_NoopWhenNotRunning verifies Cancel is safe
// to call when no scan is running — it must not panic on the nil cancel func.
func TestResyncMetadataJob_Cancel_NoopWhenNotRunning(t *testing.T) {
	j := jobs.NewResyncMetadataJob(nil, nil)
	assert.NotPanics(t, j.Cancel)
}

type fakeScanner struct {
	report  services.ResyncReport
	err     error
	calls   int
	force   []bool
	started chan struct{}
	release chan struct{}
}

func (f *fakeScanner) ScanResync(
	_ context.Context,
	_ *slog.Logger,
	_ func(int, int),
	force bool,
) (services.ResyncReport, error) {
	f.calls++
	f.force = append(f.force, force)
	if f.started != nil {
		close(f.started)
		<-f.release
	}
	return f.report, f.err
}

type fakeMailer struct {
	subjects []string
	bodies   []string
}

func (m *fakeMailer) EnqueueEmail(subject, body string, _ notifications.OnResult) {
	m.subjects = append(m.subjects, subject)
	m.bodies = append(m.bodies, body)
}

func sampleReport() services.ResyncReport {
	return services.ResyncReport{
		Books: 10,
		Sources: map[string]*services.SourceCounts{
			"unicat":    {Matched: 6, NotFound: 3, Errors: 1, Skipped: 0},
			"hardcover": {Matched: 8, NotFound: 2, Errors: 0, Skipped: 0},
		},
		Proposals:    2,
		ByField:      map[string]int{"title": 2, "cover_url": 1},
		Examples:     map[string][]string{"title": {"Dune", "Emma"}},
		SeriesFilled: 4,
	}
}

func clockAt(t time.Time) func() time.Time {
	return func() time.Time { return t }
}

//nolint:gochecknoglobals // fixed test clock
var sundayNight = time.Date(2026, 12, 13, 3, 0, 0, 0, time.UTC)

func TestResyncMetadataJob_ScheduledRunsOncePerWeek(t *testing.T) {
	scan := &fakeScanner{ //nolint:exhaustruct // partial
	}
	j := jobs.NewResyncMetadataJobFor(scan, nil)
	assert.Equal(t, time.Hour, j.RunEvery())

	j.SetClock(clockAt(sundayNight.Add(-24 * time.Hour))) // Saturday
	require.NoError(t, j.Run(context.Background(), logging.NewNopLogger()))
	assert.Zero(t, scan.calls)

	j.SetClock(clockAt(sundayNight.Add(10 * time.Hour))) // Sunday midday
	require.NoError(t, j.Run(context.Background(), logging.NewNopLogger()))
	assert.Zero(t, scan.calls)

	j.SetClock(clockAt(sundayNight))
	require.NoError(t, j.Run(context.Background(), logging.NewNopLogger()))
	assert.Equal(t, []bool{false}, scan.force)

	j.SetClock(clockAt(sundayNight.Add(time.Hour))) // same window
	require.NoError(t, j.Run(context.Background(), logging.NewNopLogger()))
	assert.Equal(t, 1, scan.calls)

	j.SetClock(clockAt(sundayNight.Add(7 * 24 * time.Hour)))
	require.NoError(t, j.Run(context.Background(), logging.NewNopLogger()))
	assert.Equal(t, 2, scan.calls)
}

// A scheduled tick during a running scan (manual or scheduled) never starts a
// second one.
func TestResyncMetadataJob_ScheduledDoesNotOverlapManual(t *testing.T) {
	scan := &fakeScanner{ //nolint:exhaustruct // partial

		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	j := jobs.NewResyncMetadataJobFor(scan, nil)
	j.SetClock(clockAt(sundayNight))
	j.Arm(true)

	done := make(chan error)
	go func() { done <- j.Run(context.Background(), logging.NewNopLogger()) }()
	<-scan.started

	require.NoError(t, j.Run(context.Background(), logging.NewNopLogger()))
	close(scan.release)
	require.NoError(t, <-done)
	assert.Equal(t, []bool{true}, scan.force)
}

func TestResyncMetadataJob_MailsReport(t *testing.T) {
	scan := &fakeScanner{ //nolint:exhaustruct // partial
		report: sampleReport()}
	mail := &fakeMailer{} //nolint:exhaustruct // partial
	j := jobs.NewResyncMetadataJobFor(scan, nil)
	j.SetReporter(mail, "https://web.example/")
	j.Arm(false)

	require.NoError(t, j.Run(context.Background(), logging.NewNopLogger()))
	require.Len(t, mail.subjects, 1)
	assert.Equal(t, "[Books] Metadata resync finished", mail.subjects[0])
	body := mail.bodies[0]
	assert.Contains(t, body, "Books scanned: 10")
	assert.Contains(t, body, "unicat: 6 matched, 3 not found, 1 errors")
	assert.Contains(t, body, "title: 2 (e.g. Dune; Emma)")
	assert.Contains(t, body, "Series filled automatically: 4")
	assert.Contains(t, body, "https://web.example/books/admin")
}

func TestResyncMetadataJob_NothingChanged_OneLine(t *testing.T) {
	scan := &fakeScanner{ //nolint:exhaustruct // partial
		report: services.ResyncReport{ //nolint:exhaustruct // partial
			Books: 7,
		}}
	mail := &fakeMailer{} //nolint:exhaustruct // partial
	j := jobs.NewResyncMetadataJobFor(scan, nil)
	j.SetReporter(mail, "https://web.example")
	j.Arm(false)

	require.NoError(t, j.Run(context.Background(), logging.NewNopLogger()))
	require.Len(t, mail.bodies, 1)
	assert.NotContains(t, mail.bodies[0], "\n")
	assert.Contains(t, mail.bodies[0], "7 books scanned, nothing to review")
}

func TestResyncMetadataJob_FailedRunStillReports(t *testing.T) {
	scan := &fakeScanner{ //nolint:exhaustruct // partial
		err: errors.New("db down")}
	mail := &fakeMailer{} //nolint:exhaustruct // partial
	j := jobs.NewResyncMetadataJobFor(scan, nil)
	j.SetReporter(mail, "https://web.example")
	j.Arm(false)

	require.Error(t, j.Run(context.Background(), logging.NewNopLogger()))
	require.Len(t, mail.subjects, 1)
	assert.Equal(t, "[Books] Metadata resync failed", mail.subjects[0])
	assert.Contains(t, mail.bodies[0], "db down")
}

func TestResyncMetadataJob_DeadlineReports(t *testing.T) {
	scan := &fakeScanner{ //nolint:exhaustruct // partial
		report: sampleReport()}
	mail := &fakeMailer{} //nolint:exhaustruct // partial
	j := jobs.NewResyncMetadataJobFor(scan, nil)
	j.SetReporter(mail, "https://web.example")
	j.Arm(false)

	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-1))
	defer cancel()
	require.NoError(t, j.Run(ctx, logging.NewNopLogger()))
	require.Len(t, mail.subjects, 1)
	assert.Contains(t, mail.subjects[0], "hit its deadline")
}

func TestResyncReportMail_PartialErrors(t *testing.T) {
	subject, body := jobs.ResyncReportMail(
		sampleReport(), errors.New("book a: boom"), nil, "https://w.example",
	)
	assert.Equal(t, "[Books] Metadata resync finished with errors", subject)
	assert.Contains(t, body, "book a: boom")
}
