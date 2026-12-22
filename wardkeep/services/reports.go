package services

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
)

const (
	maxReportTextLen  = 4000
	maxReportTrail    = 30
	maxReportEntryLen = 200
	maxReportFieldLen = 300
	maxReportTitleLen = 80
	// reportsPerWindow is how many reports one user may file per reportWindow.
	reportsPerWindow = 5
	reportWindow     = time.Hour

	bugLabel = "bug"

	// The repo user reports are filed on.
	reportRepoOwner = "xdoubleu"
	reportRepoName  = "tools.xdoubleu.com"
)

// ReportKind is what a user reports.
type ReportKind string

const (
	ReportBug  ReportKind = "bug"
	ReportIdea ReportKind = "idea"
)

// ReportContext is where the reporter was.
type ReportContext struct {
	App       string
	Route     string
	Trail     []string
	ReplayURL string
	Viewport  string
	UserAgent string
	Mobile    bool
}

// ReportInput is a user's report as the client sends it.
type ReportInput struct {
	Kind    ReportKind
	Text    string
	Context ReportContext
}

// ReportService files user reports as Backlog tasks.
type ReportService struct {
	tasks     *TaskService
	reporters ReporterRecorder
	repos     RepoStore
	now       func() time.Time

	mu   sync.Mutex
	sent map[string][]time.Time
}

func newReportService(
	tasks *TaskService, reporters ReporterRecorder, repos RepoStore,
) *ReportService {
	return &ReportService{
		tasks: tasks, reporters: reporters, repos: repos, now: time.Now,
		mu: sync.Mutex{}, sent: map[string][]time.Time{},
	}
}

// Report files the report as a Backlog task for the user, whatever its kind: a
// person's report waits for the owner's Ready move.
func (s *ReportService) Report(
	ctx context.Context,
	actor models.Actor,
	in ReportInput,
) (*models.Task, error) {
	text := strings.TrimSpace(in.Text)
	switch {
	case in.Kind != ReportBug && in.Kind != ReportIdea:
		return nil, badRequest("kind must be bug or idea")
	case text == "":
		return nil, badRequest("text is required")
	case utf8.RuneCountInString(text) > maxReportTextLen:
		return nil, badRequest("text is too long")
	}
	repoID, err := s.repoID(ctx)
	if err != nil {
		return nil, err
	}
	if !s.allow(actor.ID) {
		return nil, &domainError{
			kind: ErrRateLimited, msg: "too many reports, try again later",
		}
	}
	label := "enhancement"
	if in.Kind == ReportBug {
		label = bugLabel
	}
	task, err := s.tasks.Create(ctx, actor, repoID, TaskInput{
		Title:    reportTitle(in.Kind, text),
		Body:     reportBody(text, in.Context),
		Priority: "",
		Labels:   []string{label, "user-report"},
		Status:   models.StatusBacklog,
	})
	if err != nil {
		return nil, err
	}
	if err = s.reporters.SetReporter(ctx, task.ID, actor.ID); err != nil {
		return nil, err
	}
	return task, nil
}

func (s *ReportService) repoID(ctx context.Context) (uuid.UUID, error) {
	repos, err := s.repos.List(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	for _, r := range repos {
		if r.Owner == reportRepoOwner && r.Name == reportRepoName {
			return r.ID, nil
		}
	}
	return uuid.Nil, &domainError{kind: ErrInvalid, msg: "reports are not set up"}
}

// allow records a report by the user and reports whether it is within the limit.
func (s *ReportService) allow(userID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	recent := slices.DeleteFunc(s.sent[userID], func(t time.Time) bool {
		return now.Sub(t) >= reportWindow
	})
	if len(recent) >= reportsPerWindow {
		s.sent[userID] = recent
		return false
	}
	s.sent[userID] = append(recent, now)
	return true
}

func reportTitle(kind ReportKind, text string) string {
	first, _, _ := strings.Cut(text, "\n")
	first = strings.TrimSpace(first)
	if utf8.RuneCountInString(first) > maxReportTitleLen {
		first = string([]rune(first)[:maxReportTitleLen-1]) + "…"
	}
	return fmt.Sprintf("User report (%s): %s", kind, first)
}

// reportBody renders the text and the client's context, capping each field.
func reportBody(text string, c ReportContext) string {
	var b strings.Builder
	b.WriteString(text)
	b.WriteString("\n\n## Context\n\n")
	line := func(name, value string) {
		if value = capRunes(strings.TrimSpace(value), maxReportFieldLen); value != "" {
			fmt.Fprintf(&b, "- %s: %s\n", name, strings.ReplaceAll(value, "\n", " "))
		}
	}
	line("App", c.App)
	line("Route", c.Route)
	line("Replay", c.ReplayURL)
	line("Viewport", c.Viewport)
	line("User agent", c.UserAgent)
	fmt.Fprintf(&b, "- Mobile: %t\n", c.Mobile)
	trail := c.Trail
	if len(trail) > maxReportTrail {
		trail = trail[len(trail)-maxReportTrail:]
	}
	if len(trail) > 0 {
		b.WriteString("\n### Trail\n\n")
		for _, e := range trail {
			e = capRunes(strings.TrimSpace(e), maxReportEntryLen)
			fmt.Fprintf(&b, "1. %s\n", strings.ReplaceAll(e, "\n", " "))
		}
	}
	return b.String()
}

func capRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}
