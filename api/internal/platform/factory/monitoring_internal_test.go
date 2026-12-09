package factory

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/platform/reposignals"
	"tools.xdoubleu.com/internal/platform/sentryapi"
	"tools.xdoubleu.com/wardkeep/services"
)

type fakeSentry struct {
	sentryapi.Client

	issues []sentryapi.Issue
	err    error
}

func (f fakeSentry) ListUnresolvedIssues(context.Context) ([]sentryapi.Issue, error) {
	return f.issues, f.err
}

type fakeRepoSignals struct{}

func (fakeRepoSignals) MonitoredRepos(context.Context) ([]reposignals.Repo, error) {
	return []reposignals.Repo{{Slug: "acme/widgets", SentryProject: "widgets"}}, nil
}

func TestSentrySourceListsTheReposProjectsIssues(t *testing.T) {
	seen := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	src := sentrySource{client: fakeSentry{issues: []sentryapi.Issue{
		{Title: "Boom", Project: "widgets", Level: "error", Permalink: "u1", LastSeen: seen},
		{Title: "Hmm", Project: "widgets", Level: "warning", Permalink: "u2"},
		{Title: "Other", Project: "unclaimed", Level: "error"},
	}}, repos: fakeRepoSignals{}}

	got, err := src.Issues(t.Context())

	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "widgets: Boom", got[0].Title)
	assert.Equal(t, services.SeverityCritical, got[0].Severity)
	assert.Equal(t, "u1", got[0].Link)
	assert.Equal(t, seen, got[0].Since)
	assert.Equal(t, services.SeverityWarning, got[1].Severity)
	assert.Equal(t, "Sentry", src.Name())
}

func TestSentrySourceErrors(t *testing.T) {
	_, err := sentrySource{client: nil, repos: fakeRepoSignals{}}.Issues(t.Context())
	require.ErrorIs(t, err, errNoSentry)

	notSet := fakeSentry{err: sentryapi.ErrNotConfigured}
	_, err = sentrySource{client: notSet, repos: fakeRepoSignals{}}.Issues(t.Context())
	require.ErrorIs(t, err, errNoSentry)

	down := fakeSentry{err: errors.New("503")}
	_, err = sentrySource{client: down, repos: fakeRepoSignals{}}.Issues(t.Context())
	require.ErrorContains(t, err, "503")
}
