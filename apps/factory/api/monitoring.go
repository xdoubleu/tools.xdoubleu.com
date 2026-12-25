package factory

import (
	"context"
	"errors"
	"fmt"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/apps/factory/api/internal/services"
	"tools.xdoubleu.com/apps/factory/api/outbound/githubapp"
	"tools.xdoubleu.com/platform/api/reposignals"
	"tools.xdoubleu.com/platform/api/sentryapi"
)

// WithSentry adds the Sentry section to the monitoring page. Without it the
// section shows that Sentry is not connected.
func WithSentry(client sentryapi.Client) Option {
	return func(a *Factory) { a.sentry = client }
}

var errNoSentry = errors.New("the Sentry connection is not set up")

// sentrySource lists the unresolved issues of each registered repo's Sentry project.
type sentrySource struct {
	client sentryapi.Client
	repos  reposignals.Source
}

var _ services.MonitorSource = sentrySource{nil, nil}

func (sentrySource) Name() string { return "Sentry" }

func (s sentrySource) Issues(ctx context.Context) ([]services.Issue, error) {
	if s.client == nil {
		return nil, errNoSentry
	}
	repos, err := s.repos.MonitoredRepos(ctx)
	if err != nil {
		return nil, err
	}
	issues, err := s.client.ListUnresolvedIssues(ctx)
	if errors.Is(err, sentryapi.ErrNotConfigured) {
		return nil, errNoSentry
	}
	if err != nil {
		return nil, fmt.Errorf("list unresolved issues: %w", err)
	}
	var out []services.Issue
	for i := range issues {
		is := &issues[i]
		if reposignals.RepoForSentryProject(repos, is.Project) == "" {
			continue
		}
		severity := services.SeverityWarning
		if is.Level == "error" || is.Level == "fatal" {
			severity = domain.SeverityCritical
		}
		out = append(out, services.Issue{
			Title: is.Project + ": " + is.Title, Severity: severity,
			Link: is.Permalink, Since: is.LastSeen,
		})
	}
	return out, nil
}

// monitor is the monitoring page's three sources.
func (a *Factory) monitor() *services.Monitor {
	var reader githubapp.FindingsReader
	if r, ok := a.github.(githubapp.FindingsReader); ok {
		reader = r
	}
	return &services.Monitor{Sources: []services.MonitorSource{
		services.FactoryHealth{
			Jobs: a.services.Jobs, Routines: a.services.Routines, Now: nil,
		},
		sentrySource{client: a.sentry, repos: NewRepoSignals(a.db)},
		githubapp.NewSource(a.services.Repos, reader),
	}}
}
