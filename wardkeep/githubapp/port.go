package githubapp

import (
	"context"
	"errors"

	"tools.xdoubleu.com/wardkeep/services"
)

// API is everything the services ask of the GitHub App client.
type API interface {
	InstallationToken(ctx context.Context, owner, repo string) (Token, error)
	Access(ctx context.Context, owner, repo string) (Access, error)
	PullRequest(
		ctx context.Context,
		owner, repo string,
		number int,
	) (PullRequestStatus, error)
	MergedPullRequests(
		ctx context.Context,
		owner, repo string,
	) ([]MergedPullRequest, error)
	OpenPullRequests(
		ctx context.Context,
		owner, repo string,
	) ([]OpenPullRequest, error)
	PullRequestFiles(ctx context.Context, owner, repo string, number int) ([]string, error)
	MergePullRequest(ctx context.Context, owner, repo string, number int, sha string) error
	ClosePullRequest(ctx context.Context, owner, repo string, number int) error
	ArmAutoMerge(ctx context.Context, owner, repo string, number int) error
	PullRequestComments(
		ctx context.Context,
		owner, repo string,
		number int,
	) ([]Comment, error)
	Deployed(ctx context.Context, owner, repo, sha, release string) (bool, error)
}

// Port adapts the GitHub App client to the services' port.
type Port struct{ gh API }

var _ services.GitHub = Port{nil}

// NewPort adapts gh to the services' port.
func NewPort(gh API) Port { return Port{gh: gh} }

func mapGitHubErr(err error) error {
	switch {
	case errors.Is(err, ErrNotInstalled):
		return services.ErrNotInstalled
	case errors.Is(err, ErrPullRequestGone):
		return services.ErrPullRequestGone
	}
	return err
}

func (p Port) InstallationToken(
	ctx context.Context,
	owner, repo string,
) (services.Token, error) {
	t, err := p.gh.InstallationToken(ctx, owner, repo)
	return services.Token{Value: t.Value, ExpiresAt: t.ExpiresAt}, mapGitHubErr(err)
}

func (p Port) RepoAccess(
	ctx context.Context,
	owner, repo string,
) (services.RepoAccess, error) {
	a, err := p.gh.Access(ctx, owner, repo)
	return services.RepoAccess{
		Known: true, Covered: a.Covered, InstallURL: a.InstallURL,
	}, err
}

func (p Port) PullRequest(
	ctx context.Context,
	owner, repo string,
	number int,
) (services.PullRequestStatus, error) {
	s, err := p.gh.PullRequest(ctx, owner, repo, number)
	return services.PullRequestStatus{
		State: s.State, CI: s.CI, Review: s.Review,
		Mergeable: s.Mergeable, MergeSHA: s.MergeSHA, HeadSHA: s.HeadSHA,
		Armed: s.Armed, RequiredCI: s.RequiredCI,
	}, mapGitHubErr(err)
}

func (p Port) MergedPullRequests(
	ctx context.Context,
	owner, repo string,
) ([]services.MergedPullRequest, error) {
	pulls, err := p.gh.MergedPullRequests(ctx, owner, repo)
	out := make([]services.MergedPullRequest, len(pulls))
	for i, pr := range pulls {
		out[i] = services.MergedPullRequest(pr)
	}
	return out, mapGitHubErr(err)
}

func (p Port) OpenPullRequests(
	ctx context.Context,
	owner, repo string,
) ([]services.OpenPullRequest, error) {
	pulls, err := p.gh.OpenPullRequests(ctx, owner, repo)
	out := make([]services.OpenPullRequest, len(pulls))
	for i, pr := range pulls {
		out[i] = services.OpenPullRequest(pr)
	}
	return out, mapGitHubErr(err)
}

func (p Port) PullRequestFiles(
	ctx context.Context,
	owner, repo string,
	number int,
) ([]string, error) {
	files, err := p.gh.PullRequestFiles(ctx, owner, repo, number)
	return files, mapGitHubErr(err)
}

func (p Port) ClosePullRequest(
	ctx context.Context,
	owner, repo string,
	number int,
) error {
	return mapGitHubErr(p.gh.ClosePullRequest(ctx, owner, repo, number))
}

func (p Port) ArmAutoMerge(
	ctx context.Context,
	owner, repo string,
	number int,
) error {
	err := p.gh.ArmAutoMerge(ctx, owner, repo, number)
	var refused *MergeRefusedError
	if errors.As(err, &refused) {
		return &services.MergeRefusedError{Message: refused.Message}
	}
	return mapGitHubErr(err)
}

func (p Port) PullRequestComments(
	ctx context.Context,
	owner, repo string,
	number int,
) ([]services.PullRequestComment, error) {
	comments, err := p.gh.PullRequestComments(ctx, owner, repo, number)
	out := make([]services.PullRequestComment, len(comments))
	for i, c := range comments {
		out[i] = services.PullRequestComment(c)
	}
	return out, mapGitHubErr(err)
}

func (p Port) MergePullRequest(
	ctx context.Context,
	owner, repo string,
	number int,
	sha string,
) error {
	err := p.gh.MergePullRequest(ctx, owner, repo, number, sha)
	var refused *MergeRefusedError
	if errors.As(err, &refused) {
		return &services.MergeRefusedError{Message: refused.Message}
	}
	return mapGitHubErr(err)
}

func (p Port) Deployed(
	ctx context.Context,
	owner, repo, sha, release string,
) (bool, error) {
	ok, err := p.gh.Deployed(ctx, owner, repo, sha, release)
	return ok, mapGitHubErr(err)
}
