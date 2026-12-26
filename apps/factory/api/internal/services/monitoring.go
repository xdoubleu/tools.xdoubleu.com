package services

import (
	"context"
	"fmt"
	"slices"
	"time"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/apps/factory/api/internal/routines"
)

const (
	// HealthWindow is how far back a failed task job counts as an open issue.
	HealthWindow = 7 * 24 * time.Hour
	// failedJobsScan caps how many failed task jobs the health check reads.
	failedJobsScan = 200

	// FactorySource names the factory's own section.
	FactorySource = "Factory"
)

// SeverityWarning marks an Issue that is not an outage; domain.SeverityCritical
// the others.
const SeverityWarning = "warning"

// Issue is one open problem a MonitorSource reports.
type Issue struct {
	Title    string
	Severity string
	Link     string
	Since    time.Time
}

// MonitorSource reports the open issues of one part of the system.
type MonitorSource interface {
	// Name titles the source's section.
	Name() string
	Issues(ctx context.Context) ([]Issue, error)
}

// Section is one source's issues, or the error that kept it from reading.
type Section struct {
	Name   string
	Error  string
	Issues []Issue
}

// MonitorReport is the monitoring page's data.
type MonitorReport struct {
	// Count is the open issues of the sections that read.
	Count    int
	Sections []Section
}

// Monitor gathers its sources into one report.
type Monitor struct {
	Sources []MonitorSource
}

// Report reads every source. A source that fails shows its error in its own
// section and counts nothing.
func (m *Monitor) Report(ctx context.Context) MonitorReport {
	out := MonitorReport{Count: 0, Sections: []Section{}}
	for _, src := range m.Sources {
		sec := Section{Name: src.Name(), Error: "", Issues: []Issue{}}
		issues, err := src.Issues(ctx)
		if err != nil {
			sec.Error = err.Error()
		} else {
			sec.Issues = append(sec.Issues, issues...)
		}
		out.Count += len(sec.Issues)
		out.Sections = append(out.Sections, sec)
	}
	return out
}

// FactoryHealth reports failed task jobs and routines whose last run failed.
type FactoryHealth struct {
	Jobs     *JobService
	Routines *routines.Routines
	Now      func() time.Time
}

// Name implements MonitorSource.
func (FactoryHealth) Name() string { return FactorySource }

// Issues implements MonitorSource. A routine's failed run stays open until a later
// run of it succeeds; a failed task job for the health window.
func (h FactoryHealth) Issues(ctx context.Context) ([]Issue, error) {
	now := time.Now()
	if h.Now != nil {
		now = h.Now()
	}
	routines, err := h.Routines.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []Issue
	for i := range routines {
		r := &routines[i]
		if r.LastJob != nil && failedJob(r.LastJob) {
			out = append(out, Issue{
				Title:    fmt.Sprintf("Routine %s: last run %s", r.Name, r.LastJob.Status),
				Severity: domain.SeverityCritical, Link: "/factory/routines",
				Since: jobFinishedAt(r.LastJob),
			})
		}
	}
	failed, err := h.Jobs.jobs.FailedSince(ctx, now.Add(-HealthWindow), failedJobsScan)
	if err != nil {
		return nil, err
	}
	for i := range failed {
		j := &failed[i]
		out = append(out, Issue{
			Title:    fmt.Sprintf("Task job %s %s", jobLabel(j), j.Status),
			Severity: domain.SeverityCritical, Link: failedJobLink(j), Since: jobFinishedAt(j),
		})
	}
	slices.SortStableFunc(out, func(a, b Issue) int { return b.Since.Compare(a.Since) })
	return out, nil
}

func failedJob(j *domain.Job) bool {
	return j.Status == domain.JobFailed || j.Status == domain.JobLost
}

func jobFinishedAt(j *domain.Job) time.Time {
	if j.FinishedAt != nil {
		return *j.FinishedAt
	}
	return j.CreatedAt
}

func jobLabel(j *domain.Job) string {
	if j.TaskNumber > 0 {
		return fmt.Sprintf("T-%d", j.TaskNumber)
	}
	return j.ID.String()
}

func failedJobLink(j *domain.Job) string {
	if j.PRURL != "" {
		return j.PRURL
	}
	return "/factory"
}
