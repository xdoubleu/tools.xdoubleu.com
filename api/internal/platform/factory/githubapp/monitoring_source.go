package githubapp

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"tools.xdoubleu.com/internal/platform/factory/internal/models"
	"tools.xdoubleu.com/internal/platform/factory/internal/services"
)

// githubCacheTTL keeps the page from reading GitHub on every load.
const githubCacheTTL = time.Minute

// FindingsReader reads a repository's open problems; *Client does.
type FindingsReader interface {
	Findings(ctx context.Context, owner, repo, branch string) ([]Finding, error)
}

// RepoLister lists the registered repos.
type RepoLister interface {
	List(ctx context.Context) ([]models.Repo, error)
}

// Source is the services.MonitorSource over every registered repo: red
// default-branch workflows, open pull requests with failing checks and open
// Dependabot, code-scanning and secret-scanning alerts. The App needs read access
// to actions, checks, pull requests, security events (code scanning), Dependabot
// alerts and secret scanning alerts; without the last three the section shows the
// error beside what it could read.
type Source struct {
	Repos RepoLister
	// Reader is the App's client, or nil while none is configured.
	Reader FindingsReader
	Now    func() time.Time

	mu     sync.Mutex
	at     time.Time
	issues []services.Issue
	err    error
}

var _ services.MonitorSource = (*Source)(nil)

// NewSource reads the repos' findings through reader.
func NewSource(repos RepoLister, reader FindingsReader) *Source {
	return &Source{
		Repos: repos, Reader: reader, Now: nil, mu: sync.Mutex{},
		at: time.Time{}, issues: nil, err: nil,
	}
}

// Name implements services.MonitorSource.
func (*Source) Name() string { return "GitHub" }

func (s *Source) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Issues implements services.MonitorSource; the result is reused for a minute.
func (s *Source) Issues(ctx context.Context) ([]services.Issue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.at.IsZero() && s.now().Sub(s.at) < githubCacheTTL {
		return s.issues, s.err
	}
	s.issues, s.err = s.read(ctx)
	s.at = s.now()
	return s.issues, s.err
}

var errNoApp = errors.New("no GitHub App is configured")

func (s *Source) read(ctx context.Context) ([]services.Issue, error) {
	if s.Reader == nil {
		return nil, errNoApp
	}
	repos, err := s.Repos.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []services.Issue
	var errs []error
	for i := range repos {
		r := &repos[i]
		found, ferr := s.Reader.Findings(ctx, r.Owner, r.Name, r.DefaultBranch)
		if ferr != nil {
			errs = append(errs, fmt.Errorf("%s/%s: %w", r.Owner, r.Name, ferr))
		}
		for _, f := range found {
			out = append(out, services.Issue{
				Severity: f.Severity, Link: f.URL, Since: f.Since,
				Title: r.Owner + "/" + r.Name + ": " + f.Title,
			})
		}
	}
	return out, errors.Join(errs...)
}
