package alerts

import (
	"context"
	"log/slog"
	"net/http"

	alertjobs "tools.xdoubleu.com/apps/alerts/api/inbound/jobs"
	"tools.xdoubleu.com/platform/api/github"
	"tools.xdoubleu.com/platform/api/issuesignals"
	"tools.xdoubleu.com/platform/api/observability"
	"tools.xdoubleu.com/platform/api/reposignals"
)

// staticRepos is the monitoring scope from Alerts' own settings.
type staticRepos []reposignals.Repo

func (r staticRepos) MonitoredRepos(
	context.Context,
) ([]reposignals.Repo, error) {
	return r, nil
}

func newIssueSignalCollector(
	set Settings, logger *slog.Logger,
) *alertjobs.IssueSignalCollectorJob {
	if set.connectionsAddress == "" || set.connectionsKey == "" {
		logger.Warn(
			"CONNECTIONS_ADDRESS/CONNECTIONS_KEY not set — issue signals " +
				"will skip GitHub and Sentry",
		)
	}
	gh, sentry := issuesignals.NewClients(
		logger,
		set.connectionsAddress,
		set.connectionsKey,
		issuesignals.Scope{
			GitHubRepo:     set.githubRepo,
			SentryOrg:      set.sentryOrg,
			SentryProjects: set.sentryProjects,
		},
	)
	collector := alertjobs.NewIssueSignalCollectorJob(gh, sentry)
	if set.githubRepo != "" {
		repos := staticRepos{{
			Slug:              set.githubRepo,
			SentryProjects:    set.sentryProjects,
			RedPRLabel:        github.DependenciesLabel,
			RedPRBranchPrefix: github.ClaudeBranchPrefix,
		}}
		collector.WithRepos(repos)
	} else if set.sentryOrg != "" && len(set.sentryProjects) > 0 {
		logger.Warn(
			"ALERTS_GITHUB_REPO is not set — Sentry issues will be labelled " +
				"unassigned and GitHub signals skipped",
		)
	}
	return collector
}

// MetricsHandler exposes the Prometheus metrics Alerts collects. It is served
// on the internal metrics port, not through the gateway.
func (a *Alerts) MetricsHandler() http.Handler {
	return observability.MetricsHandler(a.settings.metricsToken)
}
