package local

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"tools.xdoubleu.com/wardkeep/githubapp"
	"tools.xdoubleu.com/wardkeep/models"
)

const (
	githubSource = "GitHub"
	// githubCacheTTL keeps the badge and page from reading GitHub on every load.
	githubCacheTTL = time.Minute
)

var errNoApp = errors.New("GitHub monitoring is off: no GitHub App is configured")

// FindingsReader reads a repository's open problems; *githubapp.Client does.
type FindingsReader interface {
	Findings(ctx context.Context, owner, repo, branch string) ([]githubapp.Finding, error)
}

// RepoLister lists the registered repos.
type RepoLister interface {
	List(ctx context.Context) ([]models.Repo, error)
}

// GitHubSource is the MonitoringSource over every registered repo: red workflows
// on the default branch, open pull requests with failing checks, and open
// Dependabot, code-scanning and secret-scanning alerts.
type GitHubSource struct {
	Repos RepoLister
	// Reader is the App's client, or nil while none is configured.
	Reader func() FindingsReader
	Now    func() time.Time

	mu     sync.Mutex
	at     time.Time
	issues []Issue
	err    error
}

// NewGitHubSource reads the repos' findings through reader.
func NewGitHubSource(repos RepoLister, reader func() FindingsReader) *GitHubSource {
	return &GitHubSource{
		Repos: repos, Reader: reader, Now: nil, mu: sync.Mutex{},
		at: time.Time{}, issues: nil, err: nil,
	}
}

// Name implements MonitoringSource.
func (*GitHubSource) Name() string { return githubSource }

func (s *GitHubSource) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Issues implements MonitoringSource; the result is reused for a minute.
func (s *GitHubSource) Issues(ctx context.Context) ([]Issue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.at.IsZero() && s.now().Sub(s.at) < githubCacheTTL {
		return s.issues, s.err
	}
	s.issues, s.err = s.read(ctx)
	s.at = s.now()
	return s.issues, s.err
}

func (s *GitHubSource) read(ctx context.Context) ([]Issue, error) {
	reader := s.Reader()
	if reader == nil {
		return nil, errNoApp
	}
	repos, err := s.Repos.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []Issue
	var errs []error
	for i := range repos {
		r := &repos[i]
		found, ferr := reader.Findings(ctx, r.Owner, r.Name, r.DefaultBranch)
		if ferr != nil {
			errs = append(errs, fmt.Errorf("%s/%s: %w", r.Owner, r.Name, ferr))
		}
		for _, f := range found {
			out = append(out, Issue{
				Source: githubSource, Severity: f.Severity, Link: f.URL, Since: f.Since,
				Title: r.Owner + "/" + r.Name + ": " + f.Title,
			})
		}
	}
	return out, errors.Join(errs...)
}
