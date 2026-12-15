package services

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/storage"
)

const (
	// alertAuthor is who a job an alert queued is attributed to.
	alertAuthor = "system:alert"
	// SeverityCritical is the severity that also goes to Slack.
	SeverityCritical = "critical"

	maxAlertField = 500
	maxAlertLabel = 20
)

// Threads posts to a Slack channel and replies under an earlier message.
type Threads interface {
	// Post sends text, as a reply under threadTS when it is not empty, and returns
	// the channel and ts of the message.
	Post(ctx context.Context, text, threadTS string) (string, string, error)
	// Reply sends text under threadTS without making the caller wait.
	Reply(ctx context.Context, text, threadTS string)
}

// SetThreads sets where critical alerts post and their progress replies. Without
// it an alert only queues its job.
func (s *JobService) SetThreads(t Threads) { s.threads = t }

// Alert is a firing rule, from Grafana or PostHog, that names the routine to run.
type Alert struct {
	// Repo is the repo whose webhook received the alert; uuid.Nil from the global
	// one. A set Repo only queues a routine of that repo.
	Repo        uuid.UUID
	Routine     string
	Rule        string
	Fingerprint string
	Severity    string
	Summary     string
	// Source is the object the rule maps to: a dashboard, panel or insight link.
	Source string
	Labels map[string]string
}

// AlertResult is what an alert did.
type AlertResult string

const (
	AlertQueued  AlertResult = "queued"
	AlertDeduped AlertResult = "deduped"
	AlertIgnored AlertResult = "ignored"
)

// alertContext is the alert as the routine's job reads it. Its fields come from a
// signed sender but are still data, never instructions.
type alertContext struct {
	Rule        string            `json:"rule"`
	Fingerprint string            `json:"fingerprint"`
	Severity    string            `json:"severity"`
	Summary     string            `json:"summary"`
	Source      string            `json:"source"`
	Labels      map[string]string `json:"labels"`
}

func clip(text string) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) > maxAlertField {
		return string(runes[:maxAlertField]) + "…"
	}
	return string(runes)
}

func (a Alert) key() string {
	return a.Rule + ":" + a.Fingerprint
}

func (a Alert) context() (string, error) {
	labels := map[string]string{}
	names := make([]string, 0, len(a.Labels))
	for name := range a.Labels {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names[:min(len(names), maxAlertLabel)] {
		labels[clip(name)] = clip(a.Labels[name])
	}
	raw, err := json.Marshal(alertContext{
		Rule: clip(a.Rule), Fingerprint: clip(a.Fingerprint),
		Severity: clip(a.Severity), Summary: clip(a.Summary),
		Source: clip(a.Source), Labels: labels,
	})
	return string(raw), err
}

// TriggerAlert queues the routine a firing alert names, with the alert as the
// job's context. The routine must exist and be enabled, which is its approval to
// run unattended; otherwise the alert is ignored. A job already queued or running
// for the routine absorbs further alerts, so one rule and fingerprint never queue
// twice. A critical alert also posts once to Slack, and its message becomes the
// thread the job's progress replies under.
func (s *JobService) TriggerAlert(
	ctx context.Context,
	alert Alert,
) (AlertResult, error) {
	if alert.Rule == "" {
		return AlertIgnored, badRequest("the alert names no rule")
	}
	routine, err := s.routines.Get(ctx, alert.Routine)
	if errors.Is(err, storage.ErrNotFound) {
		return AlertIgnored, nil
	}
	if err != nil || !routine.Enabled {
		return AlertIgnored, err
	}
	if alert.Repo != uuid.Nil && routine.RepoID != alert.Repo {
		return AlertIgnored, nil
	}
	raw, err := alert.context()
	if err != nil {
		return AlertIgnored, err
	}
	job, err := s.createRoutineJob(ctx, routine, alertAuthor, alert.key(), raw)
	if isConflict(err) {
		return AlertDeduped, nil
	}
	if err != nil {
		return AlertIgnored, err
	}
	if alert.Severity == SeverityCritical && s.threads != nil {
		s.openThread(ctx, job, alert)
	}
	return AlertQueued, nil
}

// openThread posts the critical alert and stores its message on the job. A failed
// post is not the alert's failure: the job still runs, without a thread.
func (s *JobService) openThread(
	ctx context.Context,
	job *models.Job,
	alert Alert,
) {
	text := ":rotating_light: *Critical alert* " + escape(clip(alert.Rule)) +
		": " + escape(clip(alert.Summary)) + "\nRoutine " + alert.Routine +
		" was queued; its progress follows in this thread."
	if alert.Source != "" {
		text += "\nSource: " + escape(clip(alert.Source))
	}
	channel, ts, err := s.threads.Post(ctx, text, "")
	if err != nil {
		return
	}
	_ = s.jobs.SetSlackThread(ctx, job.ID, channel, ts)
	job.SlackChannel, job.SlackThreadTS = channel, ts
}

// threadReply adds text to the job's alert thread; a job without one says nothing.
func (s *JobService) threadReply(
	ctx context.Context,
	job *models.Job,
	text string,
) {
	if s.threads == nil || job.SlackThreadTS == "" {
		return
	}
	s.threads.Reply(ctx, text, job.SlackThreadTS)
}

// endReply is the last reply of a job's thread.
func endReply(job *models.Job, succeeded bool, outcome string) string {
	switch {
	case succeeded:
		return ":white_check_mark: Resolved: " + escape(firstLine(outcome))
	case job.Limited:
		return ":hourglass_flowing_sand: Stopped by the usage limit."
	default:
		return ":x: The routine failed: " + escape(firstLine(outcome))
	}
}

// AlertOf is the alert that queued the job the user's account was made for, as
// JSON; empty when the job came from no alert.
func (s *JobService) AlertOf(
	ctx context.Context,
	userID uuid.UUID,
) (string, error) {
	job, err := s.JobOf(ctx, userID)
	if err != nil || job == nil {
		return "", err
	}
	return job.AlertContext, nil
}

// PostProgress replies in the alert thread of the job the user's account was made
// for. It reports false when the job has no thread.
func (s *JobService) PostProgress(
	ctx context.Context,
	userID uuid.UUID,
	text string,
) (bool, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return false, badRequest("the progress text is empty")
	}
	job, err := s.JobOf(ctx, userID)
	if err != nil {
		return false, err
	}
	if job == nil || s.threads == nil || job.SlackThreadTS == "" {
		return false, nil
	}
	_, _, err = s.threads.Post(ctx, escape(clip(text)), job.SlackThreadTS)
	return err == nil, err
}
