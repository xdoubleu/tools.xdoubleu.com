package services

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
)

// Pull request, CI and review states, as the factory shows them.
const (
	StateOpen   = "open"
	StateMerged = "merged"
	StateClosed = "closed"
)

// ErrNotInstalled is returned when the GitHub App isn't installed on the repository.
var ErrNotInstalled = errors.New("github app is not installed on the repository")

// ErrPullRequestGone is returned when GitHub has no such pull request.
var ErrPullRequestGone = errors.New("github: pull request not found")

// Token is an installation access token and when GitHub stops honouring it.
type Token struct {
	Value     string
	ExpiresAt time.Time
}

// PullRequestStatus is where a pull request stands. CI and Review are empty when
// there is nothing to report (no checks, no reviews) or once it is no longer open.
type PullRequestStatus struct {
	State  string
	CI     string
	Review string
	// Mergeable is "conflicting", "behind" or "blocked" when auto-merge is armed and the
	// pull request still can't merge for that reason; empty otherwise.
	Mergeable string
	// MergeSHA is the commit a merged pull request produced; empty otherwise.
	MergeSHA string
	// HeadSHA is the tip of an open pull request's branch; empty otherwise.
	HeadSHA string
	// Armed is whether auto-merge is on for an open pull request.
	Armed bool
	// RequiredCI is the state of the required check ci-pass at HeadSHA; empty when
	// it has not been reported.
	RequiredCI string
}

// MergedPullRequest is a merged pull request, with the title, branch and body its
// tasks are linked from.
type MergedPullRequest struct {
	URL    string
	Title  string
	Branch string
	Body   string
	// MergeSHA is the commit the merge produced on the base branch.
	MergeSHA string
}

// OpenPullRequest is an open pull request, with the title, branch and body its
// tasks are linked from.
type OpenPullRequest struct {
	URL    string
	Number int
	Title  string
	Branch string
	Body   string
	// SameRepo is whether the branch lives in the repo itself, not a fork.
	SameRepo bool
	// Author is the login of whoever opened it.
	Author string
	// Labels are the names of its labels.
	Labels []string
}

// PullRequestComment is a conversation comment on a pull request.
type PullRequestComment struct {
	Author string
	Body   string
}

// ErrPushNotConfigured is returned when no GitHub App is set up, so a job's work
// stays on the runner's Mac and its task goes to Needs you as before.
var ErrPushNotConfigured = errors.New("pushing is not configured")

// JobGitHub mints the token a runner pushes a job's branch with (adr-0045). It is
// optional: without it no job can push.
type JobGitHub interface {
	InstallationToken(ctx context.Context, owner, repo string) (Token, error)
}

// PullRequestSource reads where a pull request stands (adr-0045).
type PullRequestSource interface {
	PullRequest(
		ctx context.Context,
		owner, repo string,
		number int,
	) (PullRequestStatus, error)
	// MergedPullRequests lists the recently merged pull requests of a repo.
	MergedPullRequests(
		ctx context.Context,
		owner, repo string,
	) ([]MergedPullRequest, error)
	// OpenPullRequests lists the open pull requests of a repo.
	OpenPullRequests(
		ctx context.Context,
		owner, repo string,
	) ([]OpenPullRequest, error)
	// PullRequestFiles lists the paths a pull request changes.
	PullRequestFiles(ctx context.Context, owner, repo string, number int) ([]string, error)
	// MergePullRequest squash-merges a pull request whose head is still sha; a
	// refusal by GitHub is a *MergeRefusedError.
	MergePullRequest(ctx context.Context, owner, repo string, number int, sha string) error
	// ClosePullRequest closes a pull request without merging it.
	ClosePullRequest(ctx context.Context, owner, repo string, number int) error
	// ArmAutoMerge turns squash auto-merge on; a refusal by GitHub is a
	// *MergeRefusedError.
	ArmAutoMerge(ctx context.Context, owner, repo string, number int) error
	// PullRequestComments lists a pull request's conversation comments.
	PullRequestComments(
		ctx context.Context,
		owner, repo string,
		number int,
	) ([]PullRequestComment, error)
	// Deployed reports whether release contains the commit sha.
	Deployed(ctx context.Context, owner, repo, sha, release string) (bool, error)
}

// MergeRefusedError is GitHub declining a merge, with its message.
type MergeRefusedError struct{ Message string }

func (e *MergeRefusedError) Error() string { return "merge refused: " + e.Message }

// RepoAccess is whether the App's installation covers a repo. Known is false
// when GitHub couldn't say, which blocks nothing.
type RepoAccess struct {
	Known   bool
	Covered bool
	// InstallURL is where the owner adds an uncovered repo to the installation.
	InstallURL string
}

// AccessSource reports whether the App's installation covers a repo.
type AccessSource interface {
	RepoAccess(ctx context.Context, owner, repo string) (RepoAccess, error)
}

// GitHub is everything the factory asks of the GitHub App.
type GitHub interface {
	JobGitHub
	AccessSource
	PullRequestSource
}

// GitHubRef holds the GitHub App client, which the local app may set or clear
// while it runs. The zero value and a nil *GitHubRef hold nothing.
type GitHubRef struct {
	mu sync.RWMutex
	gh GitHub
}

// NewGitHubRef holds gh, which may be nil.
func NewGitHubRef(gh GitHub) *GitHubRef {
	return &GitHubRef{mu: sync.RWMutex{}, gh: gh}
}

// Get is the client, or nil when there is none.
func (r *GitHubRef) Get() GitHub {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.gh
}

// Set replaces the client; nil turns GitHub off.
func (r *GitHubRef) Set(gh GitHub) {
	r.mu.Lock()
	r.gh = gh
	r.mu.Unlock()
}

// ErrGitHubFailed is any failure to get a token from GitHub other than the App
// not being installed: worth retrying, and with none of GitHub's text.
var ErrGitHubFailed = errors.New("could not get a token from GitHub")

// RunningRepo is the repo of a running job, for the runner that claimed it.
func (s *JobService) RunningRepo(
	ctx context.Context,
	runnerID, jobID uuid.UUID,
) (*models.Repo, error) {
	job, err := s.jobs.Get(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job.Status != models.JobRunning {
		return nil, conflict("the job is no longer running")
	}
	if job.RunnerID == nil || *job.RunnerID != runnerID {
		return nil, forbidden("the job was claimed by another runner")
	}
	return s.repos.Get(ctx, job.RepoID)
}

// PushToken is a short-lived token for the repo of a running job: contents and
// pull requests write on that repo alone. Only the runner that claimed the job
// may ask for it.
func (s *JobService) PushToken(
	ctx context.Context,
	runnerID, jobID uuid.UUID,
) (Token, error) {
	if s.github.Get() == nil {
		return Token{}, ErrPushNotConfigured
	}
	repo, err := s.RunningRepo(ctx, runnerID, jobID)
	if err != nil {
		return Token{}, err
	}
	token, err := s.github.Get().InstallationToken(ctx, repo.Owner, repo.Name)
	if errors.Is(err, ErrNotInstalled) {
		return Token{}, err
	}
	if err != nil {
		return Token{}, fmt.Errorf("%w: %w", ErrGitHubFailed, err)
	}
	return token, nil
}

var pullPath = regexp.MustCompile(`^/([^/]+)/([^/]+)/pull/([1-9][0-9]*)$`)

// pullNumber is the number of raw, if it is the address of a pull request of the
// repo, as GitHub writes it. The runner reports it, so it is checked: a link on a
// task must lead to GitHub and to this repo's pulls, nowhere else.
func pullNumber(raw string, repo *models.Repo) (int, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return 0, false
	}
	m := pullPath.FindStringSubmatch(u.Path)
	if m == nil || !strings.EqualFold(m[1], repo.Owner) ||
		!strings.EqualFold(m[2], repo.Name) {
		return 0, false
	}
	n, err := strconv.Atoi(m[3])
	return n, err == nil
}

func ownPullRequest(raw string, repo *models.Repo) bool {
	_, ok := pullNumber(raw, repo)
	return ok
}

// repoAccess is what the App can do on repo; unknown without an App or when
// GitHub fails to answer.
func repoAccess(ctx context.Context, gh AccessSource, repo *models.Repo) RepoAccess {
	if gh == nil {
		return RepoAccess{Known: false, Covered: false, InstallURL: ""}
	}
	access, err := gh.RepoAccess(ctx, repo.Owner, repo.Name)
	if err != nil {
		return RepoAccess{Known: false, Covered: false, InstallURL: ""}
	}
	access.Known = true
	return access
}

// notCoveredReason is why no job runs on repo while the App can't push to it;
// empty when the repo is covered or that isn't known.
func notCoveredReason(access RepoAccess, repo *models.Repo) string {
	if !access.Known || access.Covered {
		return ""
	}
	reason := "the GitHub App isn't installed on " + repo.Owner + "/" + repo.Name +
		", so a job could not push its work."
	if access.InstallURL != "" {
		reason += " Add the repo to the installation: " + access.InstallURL
	}
	return reason
}

// requireCovered refuses to queue a job the App could not publish.
func (s *JobService) requireCovered(ctx context.Context, repo *models.Repo) error {
	access := repoAccess(ctx, s.github.Get(), repo)
	if reason := notCoveredReason(access, repo); reason != "" {
		return conflict("not run: " + reason)
	}
	return nil
}
