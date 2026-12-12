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
	// breaking: the factory closes it instead of merging it.
	breakingMarker = "factory:breaking"
)

// syncDependencies handles the open same-repo pull requests labelled
// `dependencies` that auto-merge isn't armed on: one flagged as breaking is
// closed; one whose required check passed is merged, or armed when GitHub won't
// merge it yet. Pending or failing CI is left for a later poll.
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
	if status.RequiredCI != "passing" {
		return nil
	}
	merged, _, err := s.tryMerge(ctx, o.repo, o.pull.Number, status)
	if merged || err != nil {
		return err
	}
	err = gh.ArmAutoMerge(ctx, o.repo.Owner, o.repo.Name, o.pull.Number)
	var refused *MergeRefusedError
	if errors.As(err, &refused) {
		return nil
	}
	return err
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
