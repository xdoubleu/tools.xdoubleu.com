package services

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

const (
	// dependenciesLabel is what Renovate and Dependabot put on their pull requests.
	dependenciesLabel = "dependencies"
	// breakingMarker in a trusted comment flags a dependency pull request as
	// breaking: the factory closes it.
	breakingMarker = "factory:breaking"
)

// syncDependencies closes the open same-repo pull requests labelled
// `dependencies`, with auto-merge not armed, that a trusted comment flagged as
// breaking. Renovate merges the rest itself.
func (s *JobService) syncDependencies(ctx context.Context, open []openPull) error {
	if s.github.Get() == nil {
		return nil
	}
	var failures []error
	for _, o := range open {
		if !o.pull.SameRepo || !slices.Contains(o.pull.Labels, dependenciesLabel) {
			continue
		}
		if err := s.settleDependency(ctx, o); err != nil {
			failures = append(failures, fmt.Errorf("pull request %s: %w", o.pull.URL, err))
		}
	}
	return errors.Join(failures...)
}

func (s *JobService) settleDependency(ctx context.Context, o openPull) error {
	gh := s.github.Get()
	status, err := gh.PullRequest(ctx, o.repo.Owner, o.repo.Name, o.pull.Number)
	if err != nil {
		return err
	}
	if status.State != StateOpen || status.Armed {
		return nil
	}
	comments, err := gh.PullRequestComments(ctx, o.repo.Owner, o.repo.Name, o.pull.Number)
	if err != nil {
		return err
	}
	if flaggedBreaking(comments, o.repo.Owner) {
		return gh.ClosePullRequest(ctx, o.repo.Owner, o.repo.Name, o.pull.Number)
	}
	return nil
}

// flaggedBreaking is whether a comment by the repo's owner or an App (not the
// dependency bot itself) carries the breaking marker.
func flaggedBreaking(comments []PullRequestComment, owner string) bool {
	for _, c := range comments {
		login := strings.ToLower(c.Author)
		trusted := strings.EqualFold(c.Author, owner) ||
			(strings.HasSuffix(login, "[bot]") &&
				login != "renovate[bot]" && login != "dependabot[bot]")
		if trusted && strings.Contains(c.Body, breakingMarker) {
			return true
		}
	}
	return false
}
