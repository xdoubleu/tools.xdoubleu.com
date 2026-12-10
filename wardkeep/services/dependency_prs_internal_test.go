package services

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/models"
)

type oneRepo struct {
	RepoStore
}

func testRepo() models.Repo {
	var repo models.Repo
	repo.ID, repo.Owner, repo.Name = uuid.New(), "o", "r"
	return repo
}

func (oneRepo) List(context.Context) ([]models.Repo, error) {
	return []models.Repo{testRepo()}, nil
}

type noLinked struct {
	LinkedPullRequestStore
}

func (noLinked) Open(context.Context, int) ([]models.LinkedPullRequest, error) {
	return nil, nil
}

func (noLinked) UpsertMany(context.Context, []models.LinkedPullRequest) error {
	return nil
}

type depsGitHub struct {
	GitHub
	listErr  error
	status   PullRequestStatus
	comments []PullRequestComment
	closed   bool
	armed    bool
	armErr   error
}

func (g *depsGitHub) OpenPullRequests(
	context.Context, string, string,
) ([]OpenPullRequest, error) {
	return nil, g.listErr
}

func (g *depsGitHub) PullRequest(
	context.Context, string, string, int,
) (PullRequestStatus, error) {
	return g.status, nil
}

func (g *depsGitHub) PullRequestComments(
	context.Context, string, string, int,
) ([]PullRequestComment, error) {
	return g.comments, nil
}

func (g *depsGitHub) ClosePullRequest(context.Context, string, string, int) error {
	g.closed = true
	return nil
}

func (g *depsGitHub) ArmAutoMerge(context.Context, string, string, int) error {
	g.armed = true
	return g.armErr
}

func (g *depsGitHub) MergePullRequest(
	context.Context, string, string, int, string,
) error {
	return &MergeRefusedError{Message: "behind"}
}

func TestSyncOpenRunsTheDependencyStepAndReportsAFailedListing(t *testing.T) {
	gh := &depsGitHub{} //nolint:exhaustruct // test
	gh.listErr = errors.New("listing down")
	s := &JobService{ //nolint:exhaustruct // test
		repos: oneRepo{RepoStore: nil}, linked: noLinked{LinkedPullRequestStore: nil},
		github: NewGitHubRef(gh),
	}

	err := s.syncOpen(t.Context())

	require.ErrorContains(t, err, "listing down")
}

func TestADependencyPullRequestIsArmedWhenGitHubRefusesTheMergeAndSkippedOtherwise(
	t *testing.T,
) {
	pull := OpenPullRequest{} //nolint:exhaustruct // test
	pull.Number, pull.SameRepo = 1, true
	pull.Labels = []string{dependenciesLabel}
	pr := openPull{repo: testRepo(), pull: pull, refs: nil}
	gh := &depsGitHub{} //nolint:exhaustruct // test
	gh.status.State, gh.status.RequiredCI, gh.status.HeadSHA = StateOpen, "passing", "h"
	s := &JobService{github: NewGitHubRef(gh)} //nolint:exhaustruct // test

	require.NoError(t, s.syncDependencies(t.Context(), []openPull{pr}))
	assert.True(t, gh.armed)
	assert.False(t, gh.closed)

	gh.armed = false
	gh.armErr = &MergeRefusedError{Message: "clean"}
	require.NoError(t, s.syncDependencies(t.Context(), []openPull{pr}))

	gh.status.Armed = true
	gh.armed = false
	require.NoError(t, s.syncDependencies(t.Context(), []openPull{pr}))
	assert.False(t, gh.armed, "an armed pull request is left to the lingering sync")

	gh.status.Armed = false
	gh.comments = []PullRequestComment{{Author: "o", Body: breakingMarker}}
	require.NoError(t, s.syncDependencies(t.Context(), []openPull{pr}))
	assert.True(t, gh.closed)
}
