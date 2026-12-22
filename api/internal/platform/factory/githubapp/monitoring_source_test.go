package githubapp_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/platform/factory/githubapp"
	"tools.xdoubleu.com/internal/platform/factory/internal/models"
)

type fakeRepos struct{}

func (fakeRepos) List(context.Context) ([]models.Repo, error) {
	var repo models.Repo
	repo.Owner, repo.Name, repo.DefaultBranch = "acme", "widgets", "main"
	return []models.Repo{repo}, nil
}

type fakeFindings struct {
	found []githubapp.Finding
	err   error
	calls int
}

func (f *fakeFindings) Findings(
	context.Context, string, string, string,
) ([]githubapp.Finding, error) {
	f.calls++
	return f.found, f.err
}

func TestTheSourceListsEachReposFindingsAndCachesForAMinute(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	reader := &fakeFindings{found: []githubapp.Finding{{
		Kind: githubapp.KindPullCI, Title: "PR #1 X: checks failing", URL: "pr1",
		Severity: githubapp.SeverityWarning, Since: now.Add(-time.Hour),
	}}, err: nil, calls: 0}
	src := githubapp.NewSource(fakeRepos{}, reader)
	src.Now = func() time.Time { return now }

	issues, err := src.Issues(t.Context())
	require.NoError(t, err)
	_, _ = src.Issues(t.Context())

	assert.Equal(t, "GitHub", src.Name())
	require.Len(t, issues, 1)
	assert.Equal(t, "acme/widgets: PR #1 X: checks failing", issues[0].Title)
	assert.Equal(t, "pr1", issues[0].Link)
	assert.Equal(t, 1, reader.calls)

	now = now.Add(2 * time.Minute)
	_, _ = src.Issues(t.Context())
	assert.Equal(t, 2, reader.calls)
}

func TestTheSourceNamesTheRepoOfAReadError(t *testing.T) {
	reader := &fakeFindings{found: nil, err: errors.New("alerts denied"), calls: 0}

	issues, err := githubapp.NewSource(fakeRepos{}, reader).Issues(t.Context())

	require.ErrorContains(t, err, "acme/widgets: alerts denied")
	assert.Empty(t, issues)
}

func TestTheSourceErrorsWithoutAnApp(t *testing.T) {
	_, err := githubapp.NewSource(fakeRepos{}, nil).Issues(t.Context())

	require.ErrorContains(t, err, "no GitHub App")
}
