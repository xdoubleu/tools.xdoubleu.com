// Package alerting turns a firing alert into a routine's job, and keeps the Slack
// thread such a job reports under.
package alerting

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/apps/factory/api/internal/slacktext"
	"tools.xdoubleu.com/kit/api/database"
)

const (
	// alertAuthor is who a job an alert queued is attributed to.
	alertAuthor   = "system:alert"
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

// Routines is what an alert needs of the routines.
type Routines interface {
	Get(ctx context.Context, repoID uuid.UUID, name string) (*domain.Routine, error)
	Create(
		ctx context.Context,
		routine *domain.Routine,
		createdBy, alertKey, alertContext string,
	) (*domain.Job, error)
}

// Repos lists the registered repos.
type Repos interface {
	List(ctx context.Context) ([]domain.Repo, error)
}

// Jobs records the Slack thread of a job.
type Jobs interface {
	SetSlackThread(ctx context.Context, id uuid.UUID, channel, ts string) error
}

// Accounts finds the job an account was made for.
type Accounts interface {
	JobOf(ctx context.Context, userID uuid.UUID) (*domain.Job, error)
}

// Alerting handles alerts and their threads.
type Alerting struct {
	routines Routines
	repos    Repos
	jobs     Jobs
	accounts Accounts
	threads  Threads
}

// New builds alerting; threads are set later, with SetThreads.
func New(routines Routines, repos Repos, jobs Jobs, accounts Accounts) *Alerting {
	return &Alerting{
		routines: routines, repos: repos, jobs: jobs, accounts: accounts,
		threads: nil,
	}
}

// SetThreads sets where critical alerts post and their progress replies. Without
// it an alert only queues its job.
func (s *Alerting) SetThreads(t Threads) { s.threads = t }

// AlertResult is what an alert did.
type AlertResult string

const (
	AlertQueued  AlertResult = "queued"
	AlertDeduped AlertResult = "deduped"
	AlertIgnored AlertResult = "ignored"
)

func clip(text string) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) > maxAlertField {
		return string(runes[:maxAlertField]) + "…"
	}
	return string(runes)
}

// DefaultAlertRepo is the repo an alert from the global webhook that names none
// runs its routine in, so rules written before routines were per repo keep working.
const DefaultAlertRepo = "xdoubleu/tools.xdoubleu.com"

// alertRepo is the repo an alert's routine runs in; nil when it names an unknown
// or archived one.
func (s *Alerting) alertRepo(
	ctx context.Context,
	alert Alert,
) (*domain.Repo, error) {
	ref := strings.TrimSpace(alert.RepoRef)
	if ref == "" {
		ref = alert.Labels["repo"]
	}
	if ref = strings.TrimSpace(ref); ref == "" {
		ref = DefaultAlertRepo
	}
	repos, err := s.repos.List(ctx)
	if err != nil {
		return nil, err
	}
	id, idErr := uuid.Parse(ref)
	for i := range repos {
		if alert.Repo != uuid.Nil {
			if repos[i].ID == alert.Repo {
				return &repos[i], nil
			}
			continue
		}
		if idErr == nil && repos[i].ID == id ||
			strings.EqualFold(repos[i].Owner+"/"+repos[i].Name, ref) {
			return &repos[i], nil
		}
	}
	return nil, nil //nolint:nilnil // an unknown repo is ignored, not an error
}

// Trigger queues the routine a firing alert names in the repo it names (a
// `repo` label or field, else DefaultAlertRepo), with the alert as the job's
// context. The routine must exist in that repo and be enabled, which is its approval to
// run unattended; otherwise the alert is ignored. A job already queued or running
// for the routine absorbs further alerts, so one rule and fingerprint never queue
// twice. A critical alert also posts once to Slack, and its message becomes the
// thread the job's progress replies under.
func (s *Alerting) Trigger(
	ctx context.Context,
	alert Alert,
) (AlertResult, error) {
	if alert.Rule == "" {
		return AlertIgnored, domain.Invalid("the alert names no rule")
	}
	repo, err := s.alertRepo(ctx, alert)
	if err != nil || repo == nil {
		return AlertIgnored, err
	}
	routine, err := s.routines.Get(ctx, repo.ID, alert.Routine)
	if errors.Is(err, database.ErrResourceNotFound) {
		return AlertIgnored, nil
	}
	if err != nil || !routine.Enabled {
		return AlertIgnored, err
	}
	raw, err := alert.context()
	if err != nil {
		return AlertIgnored, err
	}
	job, err := s.routines.Create(ctx, routine, alertAuthor, alert.key(), raw)
	if errors.Is(err, domain.ErrConflict) {
		return AlertDeduped, nil
	}
	if err != nil {
		return AlertIgnored, err
	}
	if alert.Severity == domain.SeverityCritical && s.threads != nil {
		s.openThread(ctx, job, alert, repo)
	}
	return AlertQueued, nil
}

// openThread posts the critical alert and stores its message on the job. A failed
// post is not the alert's failure: the job still runs, without a thread.
func (s *Alerting) openThread(
	ctx context.Context,
	job *domain.Job,
	alert Alert,
	repo *domain.Repo,
) {
	text := ":rotating_light: *Critical alert* " + slacktext.Escape(clip(alert.Rule)) +
		": " + slacktext.Escape(clip(alert.Summary)) + "\nRoutine " + alert.Routine +
		" of " + repo.Owner + "/" + repo.Name +
		" was queued; its progress follows in this thread."
	if alert.Source != "" {
		text += "\nSource: " + slacktext.Escape(clip(alert.Source))
	}
	channel, ts, err := s.threads.Post(ctx, text, "")
	if err != nil {
		return
	}
	_ = s.jobs.SetSlackThread(ctx, job.ID, channel, ts)
	job.SlackChannel, job.SlackThreadTS = channel, ts
}

// Reply adds text to the job's alert thread; a job without one says nothing.
func (s *Alerting) Reply(
	ctx context.Context,
	job *domain.Job,
	text string,
) {
	if s.threads == nil || job.SlackThreadTS == "" {
		return
	}
	s.threads.Reply(ctx, text, job.SlackThreadTS)
}

// AlertOf is the alert that queued the job the user's account was made for, as
// JSON; empty when the job came from no alert.
func (s *Alerting) AlertOf(
	ctx context.Context,
	userID uuid.UUID,
) (string, error) {
	job, err := s.accounts.JobOf(ctx, userID)
	if err != nil || job == nil {
		return "", err
	}
	return job.AlertContext, nil
}

// PostProgress replies in the alert thread of the job the user's account was made
// for. It reports false when the job has no thread.
func (s *Alerting) PostProgress(
	ctx context.Context,
	userID uuid.UUID,
	text string,
) (bool, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return false, domain.Invalid("the progress text is empty")
	}
	job, err := s.accounts.JobOf(ctx, userID)
	if err != nil {
		return false, err
	}
	if job == nil || s.threads == nil || job.SlackThreadTS == "" {
		return false, nil
	}
	_, _, err = s.threads.Post(ctx, slacktext.Escape(clip(text)), job.SlackThreadTS)
	return err == nil, err
}
