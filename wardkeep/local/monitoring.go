package local

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/services"
)

//go:embed monitoring.html
var monitoringPage []byte

const (
	// healthWindow is how far back a failed job counts as an open issue.
	healthWindow = 7 * 24 * time.Hour
	// missedGrace is how long past its interval a routine may go unqueued before
	// the schedule counts as missed.
	missedGrace = 5 * time.Minute
	// actionLogSize is how many jobs the agent action log shows.
	actionLogSize = 50
	// failedScan is how many times the log's size of recent jobs the health check reads.
	failedScan    = 4
	factorySource = "Factory"
	settingsLink  = "/settings"
)

// Severity of an Issue.
const (
	SeverityError   = "critical"
	SeverityWarning = "warning"
)

// Issue is one open problem a MonitoringSource reports.
type Issue struct {
	Source   string    `json:"source"`
	Title    string    `json:"title"`
	Severity string    `json:"severity"`
	Link     string    `json:"link"`
	Since    time.Time `json:"since"`
}

// MonitoringSource reports the open issues of one part of the system: the factory's
// health, or a connector.
type MonitoringSource interface {
	// Name titles the source's section on the page.
	Name() string
	Issues(ctx context.Context) ([]Issue, error)
}

// optionalSource is a MonitoringSource that can be switched off; the page leaves
// it out while Enabled is false.
type optionalSource interface{ Enabled() bool }

// JobLog lists recent jobs, newest first; sqlite.Store implements it.
type JobLog interface {
	RecentJobs(ctx context.Context, since time.Time, limit int) ([]models.Job, error)
}

// FactoryHealth reports failed jobs, failed routine runs and missed schedules.
type FactoryHealth struct {
	Svc *services.Services
	Log JobLog
	Now func() time.Time
}

// Name implements MonitoringSource.
func (FactoryHealth) Name() string { return factorySource }

func (h FactoryHealth) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

func finishedAt(j *models.Job) time.Time {
	if j.FinishedAt != nil {
		return *j.FinishedAt
	}
	return j.CreatedAt
}

// Issues implements MonitoringSource. A routine's failed run stays open until a
// later run of it succeeds; a failed task job for the window.
func (h FactoryHealth) Issues(ctx context.Context) ([]Issue, error) {
	now := h.now()
	routines, err := h.Svc.Jobs.ListRoutines(ctx)
	if err != nil {
		return nil, err
	}
	var out []Issue
	for i := range routines {
		out = append(out, routineIssues(&routines[i], now)...)
	}
	jobs, err := h.Log.RecentJobs(ctx, now.Add(-healthWindow), actionLogSize*failedScan)
	if err != nil {
		return nil, err
	}
	for i := range jobs {
		j := &jobs[i]
		if j.Routine == "" && j.Kind != models.JobKindChat && failedJob(j) {
			out = append(out, Issue{
				Source: factorySource, Severity: SeverityError, Link: jobLink(j),
				Title: fmt.Sprintf("Task job %s %s", jobLabel(j), j.Status),
				Since: finishedAt(j),
			})
		}
	}
	slices.SortStableFunc(out, func(a, b Issue) int { return b.Since.Compare(a.Since) })
	return out, nil
}

func failedJob(j *models.Job) bool {
	return j.Status == models.JobFailed || j.Status == models.JobLost
}

func routineIssues(r *models.Routine, now time.Time) []Issue {
	var out []Issue
	if r.LastJob != nil && failedJob(r.LastJob) {
		out = append(out, Issue{
			Source: factorySource, Severity: SeverityError, Link: settingsLink,
			Title: fmt.Sprintf("Routine %s: last run %s", r.Name, r.LastJob.Status),
			Since: finishedAt(r.LastJob),
		})
	}
	if !r.Enabled || r.IntervalMinutes <= 0 {
		return out
	}
	if r.LastJob != nil && !r.LastJob.Status.Finished() {
		return out
	}
	interval := time.Duration(r.IntervalMinutes) * time.Minute
	last := r.CreatedAt
	if r.LastJob != nil {
		last = r.LastJob.CreatedAt
	}
	if due := last.Add(interval + missedGrace); now.After(due) {
		out = append(out, Issue{
			Source: factorySource, Severity: SeverityWarning, Link: settingsLink,
			Title: fmt.Sprintf("Routine %s missed its schedule (every %d min)",
				r.Name, r.IntervalMinutes),
			Since: last.Add(interval),
		})
	}
	return out
}

func jobLabel(j *models.Job) string {
	switch {
	case j.Routine != "":
		return "routine " + j.Routine
	case j.TaskNumber > 0:
		return fmt.Sprintf("T-%d", j.TaskNumber)
	}
	return j.ID.String()
}

func jobLink(j *models.Job) string {
	return cmp.Or(j.PRURL, "/")
}

// Monitor gathers the sources into the Monitoring page.
type Monitor struct {
	Sources []MonitoringSource
	Log     JobLog
	Logger  *slog.Logger
	Now     func() time.Time
}

// ReportIssue is an Issue with its age.
type ReportIssue struct {
	Issue

	AgeSeconds int64 `json:"ageSeconds"`
}

// ReportSection is one source's issues.
type ReportSection struct {
	Name   string        `json:"name"`
	Error  string        `json:"error,omitempty"`
	Issues []ReportIssue `json:"issues"`
}

// ReportAction is one job of the agent action log.
type ReportAction struct {
	Job       string    `json:"job"`
	Status    string    `json:"status"`
	Harness   string    `json:"harness"`
	Outcome   string    `json:"outcome"`
	Link      string    `json:"link"`
	CreatedAt time.Time `json:"createdAt"`
}

// MonitorReport is the Monitoring page's data.
type MonitorReport struct {
	Count    int             `json:"count"`
	Sections []ReportSection `json:"sections"`
	Actions  []ReportAction  `json:"actions"`
}

func (m *Monitor) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

// Report is what the page shows. A source that fails shows its error in its own
// section and counts for nothing.
func (m *Monitor) Report(ctx context.Context) (MonitorReport, error) {
	now := m.now()
	out := MonitorReport{
		Count: 0, Sections: []ReportSection{}, Actions: []ReportAction{},
	}
	for _, src := range m.Sources {
		if opt, ok := src.(optionalSource); ok && !opt.Enabled() {
			continue
		}
		sec := ReportSection{Name: src.Name(), Error: "", Issues: []ReportIssue{}}
		issues, err := src.Issues(ctx)
		if err != nil {
			m.Logger.WarnContext(ctx, "monitoring source failed",
				"source", src.Name(), "error", err)
			sec.Error = err.Error()
		}
		for _, is := range issues {
			sec.Issues = append(sec.Issues, ReportIssue{
				Issue: is, AgeSeconds: int64(now.Sub(is.Since).Seconds()),
			})
		}
		out.Count += len(sec.Issues)
		out.Sections = append(out.Sections, sec)
	}
	jobs, err := m.Log.RecentJobs(ctx, now.Add(-healthWindow), actionLogSize)
	if err != nil {
		return out, err
	}
	for i := range jobs {
		j := &jobs[i]
		out.Actions = append(out.Actions, ReportAction{
			Job: jobLabel(j), Status: string(j.Status), Harness: string(j.Harness),
			Outcome: firstLine(j.Outcome), Link: jobLink(j), CreatedAt: j.CreatedAt,
		})
	}
	return out, nil
}

// OpenIssues is the count the menu-bar badge shows.
func (m *Monitor) OpenIssues(ctx context.Context) (int, error) {
	rep, err := m.Report(ctx)
	return rep.Count, err
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}

// WithMonitoring serves the Monitoring page (GET /monitoring) and its data
// (GET /local/monitoring) ahead of next, behind the loopback Host check.
func WithMonitoring(m *Monitor, logger *slog.Logger, next http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /monitoring", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(monitoringPage)
	})
	mux.HandleFunc("GET /local/monitoring", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		rep, err := m.Report(r.Context())
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(struct {
				Error string `json:"error"`
			}{err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(rep)
	})
	mux.Handle("/", next)
	return localOnly(logger, mux)
}
