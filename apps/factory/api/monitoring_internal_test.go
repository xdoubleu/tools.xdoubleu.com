package factory

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/apps/factory/api/internal/services"
	"tools.xdoubleu.com/platform/api/reposignals"
	"tools.xdoubleu.com/platform/api/sentryapi"
)

type fakeSentry struct {
	sentryapi.Client

	issues []sentryapi.Issue
	err    error
}

func sentryIssue(title, project, level, link string, seen time.Time) sentryapi.Issue {
	return sentryapi.Issue{
		ID: "", Title: title, Culprit: "", Permalink: link, Count: 0, LastSeen: seen,
		Level: level, Project: project,
	}
}

func (f fakeSentry) ListUnresolvedIssues(context.Context) ([]sentryapi.Issue, error) {
	return f.issues, f.err
}

type fakeRepoSignals struct{}

func (fakeRepoSignals) MonitoredRepos(context.Context) ([]reposignals.Repo, error) {
	return []reposignals.Repo{{
		Slug:           "acme/widgets",
		SentryProjects: []string{"widgets", "widgets-web"},
		RedPRLabel:     "", RedPRBranchPrefix: "",
	}}, nil
}

func TestSentrySourceListsTheReposProjectsIssues(t *testing.T) {
	seen := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	issues := []sentryapi.Issue{
		sentryIssue("Boom", "widgets", "error", "u1", seen),
		sentryIssue("Hmm", "widgets", "warning", "u2", time.Time{}),
		sentryIssue("Other", "unclaimed", "error", "", time.Time{}),
	}
	src := sentrySource{
		client: fakeSentry{Client: nil, issues: issues, err: nil}, repos: fakeRepoSignals{},
	}

	got, err := src.Issues(t.Context())

	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "widgets: Boom", got[0].Title)
	assert.Equal(t, domain.SeverityCritical, got[0].Severity)
	assert.Equal(t, "u1", got[0].Link)
	assert.Equal(t, seen, got[0].Since)
	assert.Equal(t, services.SeverityWarning, got[1].Severity)
	assert.Equal(t, "Sentry", src.Name())
}

func TestSentrySourceErrors(t *testing.T) {
	_, err := sentrySource{client: nil, repos: fakeRepoSignals{}}.Issues(t.Context())
	require.ErrorIs(t, err, errNoSentry)

	notSet := fakeSentry{Client: nil, issues: nil, err: sentryapi.ErrNotConfigured}
	_, err = sentrySource{client: notSet, repos: fakeRepoSignals{}}.Issues(t.Context())
	require.ErrorIs(t, err, errNoSentry)

	down := fakeSentry{Client: nil, issues: nil, err: errors.New("503")}
	_, err = sentrySource{client: down, repos: fakeRepoSignals{}}.Issues(t.Context())
	require.ErrorContains(t, err, "503")
}
