package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
)

// syncLingering records every open same-repo pull request with auto-merge armed,
// task-linked or not, and whether it lingers: it conflicts with the base, or the
// required check failed at its current head. Pending CI is not lingering. It
// records only the repos listed, and leaves a repo as it was when any of its pull
// requests couldn't be read, so a failed read never forgets one.
func (s *JobService) syncLingering(
	ctx context.Context,
	listed map[uuid.UUID]models.Repo,
	open []openPull,
) error {
	rows := map[uuid.UUID][]models.LingeringPullRequest{}
	for id := range listed {
		rows[id] = nil
	}
	var failures []error
	for _, o := range open {
		if !o.pull.SameRepo {
			continue
		}
		status, err := s.github.Get().PullRequest(
			ctx, o.repo.Owner, o.repo.Name, o.pull.Number)
		if err != nil {
			failures = append(failures, fmt.Errorf("pull request %s: %w", o.pull.URL, err))
			delete(rows, o.repo.ID)
			continue
		}
		if status.State != StateOpen || !status.Armed {
			continue
		}
		s.mergeIfClean(ctx, o.repo, o.pull.Number, status)
		if _, ok := rows[o.repo.ID]; ok {
			rows[o.repo.ID] = append(rows[o.repo.ID], lingeringRow(o, status))
		}
	}
	for id, ps := range rows {
		err := s.lingering.Replace(ctx, id, ps)
		if err == nil {
			err = s.fixLingering(ctx, listed[id], ps)
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func lingeringRow(o openPull, status PullRequestStatus) models.LingeringPullRequest {
	reason := ""
	switch {
	case status.Mergeable == mergeConflicting:
		reason = models.LingerConflicting
	case status.RequiredCI == "failing":
		reason = models.LingerCIFailed
	}
	return models.LingeringPullRequest{
		URL: o.pull.URL, RepoID: o.repo.ID, Number: o.pull.Number, Branch: o.pull.Branch,
		HeadSHA: status.HeadSHA, Lingering: reason != "", Reason: reason,
		Author: o.pull.Author,
	}
}

// mergeIfClean squash-merges an armed pull request that is green and mergeable but
// has not merged: auto-merge can miss one that went green before it was armed. A
// refusal leaves it for the next poll.
func (s *JobService) mergeIfClean(
	ctx context.Context,
	repo models.Repo,
	number int,
	status PullRequestStatus,
) {
	if status.State == StateOpen && status.Armed {
		_, _, _ = s.tryMerge(ctx, repo, number, status)
	}
}

// tryMerge squash-merges a pull request whose required check passed and that
// neither conflicts nor is behind. It reports whether it merged, and otherwise
// the message GitHub refused with; both are empty for a pull request not
// eligible or on a failure that isn't a refusal, which comes back as err.
func (s *JobService) tryMerge(
	ctx context.Context,
	repo models.Repo,
	number int,
	status PullRequestStatus,
) (bool, string, error) {
	if s.github.Get() == nil || status.RequiredCI != "passing" || status.Mergeable != "" ||
		status.HeadSHA == "" {
		return false, "", nil
	}
	err := s.github.Get().MergePullRequest(
		ctx, repo.Owner, repo.Name, number, status.HeadSHA)
	var refused *MergeRefusedError
	switch {
	case err == nil:
		return true, "", nil
	case errors.As(err, &refused):
		return false, refused.Message, nil
	}
	return false, "", err
}
