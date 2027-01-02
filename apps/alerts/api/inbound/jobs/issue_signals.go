// Package jobs contains Alerts' background jobs.
package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"tools.xdoubleu.com/common/api/clients/github"
	"tools.xdoubleu.com/common/api/clients/sentryapi"
	essentialogger "tools.xdoubleu.com/common/api/kit/logging"
	"tools.xdoubleu.com/common/api/reposignals"
)

// Issue-signal gauges, refreshed on a timer (never at scrape time) because
// the GitHub and Sentry APIs are rate-limited.
//
//nolint:gochecknoglobals //Prometheus collectors are process-wide by design
var (
	githubFailingPullRequests = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "github_failing_pull_requests",
		Help: "Open pull requests with at least one failing CI check.",
	})
	githubFailingPullRequestsByRepo = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "github_failing_pull_requests_by_repo",
		Help: "Open pull requests in a registered repo's red-PR scope with at " +
			"least one failing CI check.",
	}, []string{"repo"})
	githubWorkflowRunFailed = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "github_workflow_run_failed",
		Help: "1 when the most recent completed workflow run on the main " +
			"branch failed, else 0.",
	}, []string{"branch"})
	githubWorkflowRunDurationSeconds = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "github_workflow_run_duration_seconds",
		// Label is "workflow", not "job", which collides with the scrape job label.
		Help: "Duration of the most recent completed run of each GitHub Actions " +
			"workflow on the default branch, in seconds.",
	}, []string{"workflow"})
	githubOpenSecurityAlerts = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "github_open_security_alerts",
		Help: "Open Dependabot, code-scanning and secret-scanning alerts, by severity.",
	}, []string{"severity"})
	githubSecurityAlertsFetchOK = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "github_security_alerts_fetch_ok",
		Help: "1 when the last security-alert fetch succeeded, 0 when GitHub " +
			"isn't connected or the fetch failed (e.g. a 403 for a missing " +
			"scope or permission), so github_open_security_alerts is stale.",
	})
	sentryUnresolvedIssues = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "sentry_unresolved_issues",
		Help: "Unresolved error- and fatal-level Sentry issues across every " +
			"project the connected token can see.",
	})
	sentryUnresolvedIssuesByRepo = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "sentry_unresolved_issues_by_repo",
		Help: "Unresolved Sentry issues by the registered repo that owns their " +
			"project; " + unassignedRepo + " when no repo claims it.",
	}, []string{"repo"})
	sentryUnresolvedFetchOK = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "sentry_unresolved_issues_fetch_ok",
		Help: "1 when the last Sentry unresolved-issue fetch succeeded, 0 when " +
			"Sentry isn't configured, the fetch failed, or none has run yet, so " +
			"sentry_unresolved_issues is stale and its 0 can't be trusted.",
	})
)

const mainBranch = "main"

// unassignedRepo is the repo label of Sentry issues no repo claims.
const unassignedRepo = "unassigned"

const millisPerSecond = 1000

// seededSeverities always get a series, so zero open alerts reads as 0
// rather than an absent gauge that looks like a dead collector.
//
//nolint:gochecknoglobals //small fixed list, read-only
var seededSeverities = []string{"critical", "high", "medium", "low"}

type failingPRLister interface {
	ListFailingPullRequests(ctx context.Context) ([]github.PullRequest, error)
	ListFailingPullRequestsIn(
		ctx context.Context, repo string, scope github.PRScope,
	) ([]github.PullRequest, error)
}

type securityAlertLister interface {
	ListSecurityAlerts(ctx context.Context) ([]github.SecurityAlert, error)
}

type workflowRunsLister interface {
	ListWorkflowRuns(ctx context.Context) ([]github.WorkflowRun, error)
}

type issueSignalGithubClient interface {
	failingPRLister
	securityAlertLister
	workflowRunsLister
}

type unresolvedIssueLister interface {
	ListUnresolvedIssues(ctx context.Context) ([]sentryapi.Issue, error)
}

// runEvery is the poll interval of the issue-signal collector.
const runEvery = 5 * time.Minute

// IssueSignalCollectorJob refreshes the external issue-signal gauges. A
// disconnected provider leaves its gauge untouched; other errors are logged.
// Run always returns nil.
type IssueSignalCollectorJob struct {
	gh     issueSignalGithubClient
	sentry unresolvedIssueLister
	repos  reposignals.Source
}

// WithRepos makes the PR and Sentry signals follow the configured repos'
// scopes. Without it, or while none is registered, they cover the picked
// GitHub repo and every picked Sentry project.
func (j *IssueSignalCollectorJob) WithRepos(
	repos reposignals.Source,
) *IssueSignalCollectorJob {
	j.repos = repos
	return j
}

// monitoredRepos lists the configured repos; none when unwired or unreadable.
func (j *IssueSignalCollectorJob) monitoredRepos(
	ctx context.Context, logger *slog.Logger,
) []reposignals.Repo {
	if j.repos == nil {
		return nil
	}
	repos, err := j.repos.MonitoredRepos(ctx)
	if err != nil {
		logger.WarnContext(ctx,
			"issue-signal-collector: failed to list monitored repos",
			essentialogger.ErrAttr(err))
		return nil
	}
	return repos
}

// NewIssueSignalCollectorJob builds the collector. It seeds the fetch-ok gauge
// to 1: a fresh process has no fetch to have failed yet, and the gauge's zero
// value would otherwise pend SecurityAlertsUnreadable on every deploy until
// the first run.
func NewIssueSignalCollectorJob(
	gh issueSignalGithubClient,
	sentry unresolvedIssueLister,
) *IssueSignalCollectorJob {
	githubSecurityAlertsFetchOK.Set(1)
	return &IssueSignalCollectorJob{
		gh:     gh,
		sentry: sentry,
		repos:  nil,
	}
}

func (j *IssueSignalCollectorJob) ID() string {
	return "collect-issue-signals"
}

// RunEvery returns the shared runEvery.
func (j *IssueSignalCollectorJob) RunEvery() time.Duration {
	return runEvery
}

// logAPIErr logs transient errors at Warn and others at Error (Sentry).
func logAPIErr(
	ctx context.Context, logger *slog.Logger, msg string, err error, transient bool,
) {
	if transient {
		logger.WarnContext(ctx, msg, essentialogger.ErrAttr(err))
		return
	}
	logger.ErrorContext(ctx, msg, essentialogger.ErrAttr(err))
}

func (j *IssueSignalCollectorJob) Run(
	ctx context.Context,
	logger *slog.Logger,
) error {
	j.collectFailingPullRequests(ctx, logger)
	j.collectWorkflowRuns(ctx, logger)
	j.collectSecurityAlerts(ctx, logger)
	j.collectSentryIssues(ctx, logger)
	return nil
}

func (j *IssueSignalCollectorJob) collectFailingPullRequests(
	ctx context.Context,
	logger *slog.Logger,
) {
	repos := j.monitoredRepos(ctx, logger)
	if len(repos) == 0 {
		j.collectPickedRepoFailingPullRequests(ctx, logger)
		return
	}

	counts := make(map[string]int, len(repos))
	total := 0
	for _, r := range repos {
		prs, err := j.gh.ListFailingPullRequestsIn(ctx, r.Slug, github.PRScope{
			Label:        r.RedPRLabel,
			BranchPrefix: r.RedPRBranchPrefix,
		})
		if errors.Is(err, github.ErrNotConfigured) {
			logger.WarnContext(ctx,
				"issue-signal-collector: GitHub is not connected; skipping failing PRs")
			return
		}
		if errors.Is(err, github.ErrNotFound) {
			// Unreadable to the credential: leave the repo out of the total.
			logger.WarnContext(ctx,
				"issue-signal-collector: repo not readable, skipping",
				slog.String("repo", r.Slug), essentialogger.ErrAttr(err))
			continue
		}
		if err != nil {
			// A partial total would read as the others having recovered, so
			// leave every gauge as it was.
			logAPIErr(ctx, logger,
				"issue-signal-collector: failed to list failing pull requests for "+
					r.Slug,
				err, github.IsTransientAPIError(err))
			return
		}
		counts[r.Slug] = len(prs)
		total += len(prs)
	}
	githubFailingPullRequests.Set(float64(total))
	githubFailingPullRequestsByRepo.Reset()
	for slug, n := range counts {
		githubFailingPullRequestsByRepo.WithLabelValues(slug).Set(float64(n))
	}
}

// collectPickedRepoFailingPullRequests is the fallback while no repo is
// configured: the picked GitHub repo under the default scope.
func (j *IssueSignalCollectorJob) collectPickedRepoFailingPullRequests(
	ctx context.Context,
	logger *slog.Logger,
) {
	prs, err := j.gh.ListFailingPullRequests(ctx)
	if errors.Is(err, github.ErrNotConfigured) {
		logger.WarnContext(ctx,
			"issue-signal-collector: GitHub is not connected; skipping failing PRs")
		return
	}
	if err != nil {
		logAPIErr(ctx, logger,
			"issue-signal-collector: failed to list failing pull requests",
			err, github.IsTransientAPIError(err))
		return
	}
	githubFailingPullRequests.Set(float64(len(prs)))
}

func (j *IssueSignalCollectorJob) collectWorkflowRuns(
	ctx context.Context,
	logger *slog.Logger,
) {
	runs, err := j.gh.ListWorkflowRuns(ctx)
	if errors.Is(err, github.ErrNotConfigured) {
		logger.WarnContext(ctx,
			"issue-signal-collector: GitHub is not connected; skipping workflow runs")
		return
	}
	if err != nil {
		logAPIErr(ctx, logger,
			"issue-signal-collector: failed to list workflow runs",
			err, github.IsTransientAPIError(err))
		return
	}

	// mainFailed is 1 iff the most recent completed run on main concluded
	// failure. Counting every failure in ListWorkflowRuns' last-20-push window
	// kept the gauge set for ~8h after a transient red push, so IssueMainCIRed
	// fired while main was green.
	mainFailed := 0.0
	haveMainRun := false
	var latestMain github.WorkflowRun
	latestByWorkflow := make(map[string]github.WorkflowRun)
	for _, run := range runs {
		if run.Branch == mainBranch && run.Status == "completed" {
			if !haveMainRun || run.StartedAt.After(latestMain.StartedAt) {
				haveMainRun = true
				latestMain = run
			}
		}
		if run.Branch != mainBranch || run.Status != "completed" {
			continue
		}
		if cur, ok := latestByWorkflow[run.Name]; !ok ||
			run.StartedAt.After(cur.StartedAt) {
			latestByWorkflow[run.Name] = run
		}
	}
	if haveMainRun && latestMain.Conclusion == "failure" {
		mainFailed = 1
	}
	githubWorkflowRunFailed.Reset()
	githubWorkflowRunFailed.WithLabelValues(mainBranch).Set(mainFailed)

	githubWorkflowRunDurationSeconds.Reset()
	for name, run := range latestByWorkflow {
		githubWorkflowRunDurationSeconds.WithLabelValues(name).
			Set(float64(run.DurationMs) / millisPerSecond)
	}
}

// collectSecurityAlerts leaves github_open_security_alerts untouched on
// failure and records it in github_security_alerts_fetch_ok instead.
func (j *IssueSignalCollectorJob) collectSecurityAlerts(
	ctx context.Context,
	logger *slog.Logger,
) {
	alerts, err := j.gh.ListSecurityAlerts(ctx)
	if errors.Is(err, github.ErrNotConfigured) {
		githubSecurityAlertsFetchOK.Set(0)
		logger.WarnContext(ctx,
			"issue-signal-collector: GitHub is not connected; skipping security alerts")
		return
	}
	if err != nil {
		githubSecurityAlertsFetchOK.Set(0)
		logAPIErr(ctx, logger,
			"issue-signal-collector: failed to list security alerts",
			err, github.IsTransientAPIError(err))
		return
	}

	bySeverity := make(map[string]int, len(seededSeverities))
	for _, severity := range seededSeverities {
		bySeverity[severity] = 0
	}
	for _, alert := range alerts {
		bySeverity[alert.Severity]++
	}
	githubOpenSecurityAlerts.Reset()
	for severity, count := range bySeverity {
		githubOpenSecurityAlerts.WithLabelValues(severity).Set(float64(count))
	}
	githubSecurityAlertsFetchOK.Set(1)
}

// collectSentryIssues sets sentry_unresolved_issues and records the fetch
// outcome in sentry_unresolved_issues_fetch_ok; the count is left untouched on
// failure, so consumers must read it only while fetch_ok is 1. It's a gauge
// because Grafana can't alert on the grafana-sentry-datasource Issues query
// directly.
func (j *IssueSignalCollectorJob) collectSentryIssues(
	ctx context.Context,
	logger *slog.Logger,
) {
	issues, err := j.sentry.ListUnresolvedIssues(ctx)
	if errors.Is(err, sentryapi.ErrNotConfigured) {
		sentryUnresolvedFetchOK.Set(0)
		logger.WarnContext(ctx,
			"issue-signal-collector: Sentry is not connected; skipping unresolved issues")
		return
	}
	if err != nil {
		sentryUnresolvedFetchOK.Set(0)
		logAPIErr(ctx, logger,
			"issue-signal-collector: failed to list unresolved Sentry issues",
			err, sentryapi.IsTransientAPIError(err))
		return
	}
	issues = errorLevelIssues(issues)
	sentryUnresolvedIssues.Set(float64(len(issues)))
	sentryUnresolvedFetchOK.Set(1)

	repos := j.monitoredRepos(ctx, logger)
	sentryUnresolvedIssuesByRepo.Reset()
	for _, is := range issues {
		repo := reposignals.RepoForSentryProject(repos, is.Project)
		if repo == "" {
			repo = unassignedRepo
		}
		sentryUnresolvedIssuesByRepo.WithLabelValues(repo).Inc()
	}
}

// errorLevelIssues drops info-, warning- and debug-level issues, which aren't
// outages; an unset level is kept.
func errorLevelIssues(issues []sentryapi.Issue) []sentryapi.Issue {
	kept := make([]sentryapi.Issue, 0, len(issues))
	for _, is := range issues {
		switch is.Level {
		case "info", "warning", "debug":
		default:
			kept = append(kept, is)
		}
	}
	return kept
}
