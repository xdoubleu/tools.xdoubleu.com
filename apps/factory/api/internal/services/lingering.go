package services

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database"
)

// syncLingering records every open same-repo pull request with auto-merge armed,
// task-linked or not, and whether it lingers: it conflicts with the base, or the
// required check failed at its current head. Pending CI is not lingering. It
// records only the repos listed, and leaves a repo as it was when any of its pull
// requests couldn't be read, so a failed read never forgets one.
func (s *JobService) syncLingering(
	ctx context.Context,
	listed map[uuid.UUID]domain.Repo,
	open []openPull,
) error {
	rows := map[uuid.UUID][]domain.LingeringPullRequest{}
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
	if len(rows) == 0 {
		return errors.Join(failures...)
	}
	// One write and one task read for every repo, however many there are.
	if err := s.lingering.ReplaceMany(ctx, rows); err != nil {
		return errors.Join(append(failures, err)...)
	}
	giveUps, err := s.openGiveUps(ctx)
	if err != nil {
		failures = append(failures, err)
	}
	for id, ps := range rows {
		err = s.fixLingering(ctx, listed[id], ps)
		if err == nil && giveUps != nil {
			err = s.closeSettledLingering(ctx, giveUps[id], openURLs(open, id), ps)
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func lingeringRow(o openPull, status PullRequestStatus) domain.LingeringPullRequest {
	reason := ""
	switch {
	case status.Mergeable == mergeConflicting:
		reason = domain.LingerConflicting
	case status.RequiredCI == "failing", status.Mergeable == mergeBlocked:
		reason = domain.LingerCIFailed
	}
	return domain.LingeringPullRequest{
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
	repo domain.Repo,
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
	repo domain.Repo,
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

// openGiveUps is the give-up tasks no job is working on and that are not done,
// with their bodies, by repo. Two queries cover every repo; Find leaves bodies
// out, so the candidates are read again by key.
func (s *JobService) openGiveUps(
	ctx context.Context,
) (map[uuid.UUID][]*domain.Task, error) {
	found, err := s.tasks.Find(ctx, domain.TaskFilter{
		Query: "(lingering:", Status: "", RepoID: nil,
		Label: routineFoundLabel, Signal: "",
	})
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for i := range found {
		if found[i].Status != domain.StatusDone &&
			found[i].Status != domain.StatusInProgress {
			ids = append(ids, found[i].ID)
		}
	}
	out := map[uuid.UUID][]*domain.Task{}
	if len(ids) == 0 {
		return out, nil
	}
	tasks, err := s.tasks.ByKeys(ctx, ids, nil)
	if err != nil {
		return nil, err
	}
	for i := range tasks {
		out[tasks[i].RepoID] = append(out[tasks[i].RepoID], &tasks[i])
	}
	return out, nil
}

// closeSettledLingering moves each of a repo's open give-up tasks to Done once
// its pull request is merged, closed or no longer lingering.
func (s *JobService) closeSettledLingering(
	ctx context.Context,
	tasks []*domain.Task,
	open map[string]bool,
	ps []domain.LingeringPullRequest,
) error {
	var failures []error
	for _, t := range tasks {
		url, ok := lingeringTaskURL(t.Body)
		if !ok || !lingeringSettled(url, open, ps) {
			continue
		}
		if err := s.finishTask(ctx, t.ID, systemAuthor,
			"The pull request "+url+" no longer lingers: it was merged, closed "+
				"or fixed.", domain.StatusDone); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// lingeringTaskURL is the pull request a give-up task's key names: the body ends
// with "(lingering:<url>@<head>)".
func lingeringTaskURL(body string) (string, bool) {
	const prefix = "(lingering:"
	i := strings.LastIndex(body, prefix)
	if i < 0 {
		return "", false
	}
	key, _, ok := strings.Cut(body[i+len(prefix):], ")")
	if !ok {
		return "", false
	}
	at := strings.LastIndex(key, "@")
	if at <= 0 {
		return "", false
	}
	return key[:at], true
}

// lingeringSettled is whether a pull request no longer needs its give-up task:
// it isn't open, or it is armed and neither conflicts nor fails ci-pass.
func lingeringSettled(
	url string,
	open map[string]bool,
	ps []domain.LingeringPullRequest,
) bool {
	if !open[url] {
		return true
	}
	for _, p := range ps {
		if p.URL == url {
			return !p.Lingering
		}
	}
	return false
}

// openURLs is the set of a repo's open pull requests.
func openURLs(open []openPull, repoID uuid.UUID) map[string]bool {
	urls := map[string]bool{}
	for _, o := range open {
		if o.repo.ID == repoID {
			urls[o.pull.URL] = true
		}
	}
	return urls
}

// LingeringGate lists the lingering pull requests that hold auto pickup, each with
// what is handling it.
func (s *JobService) LingeringGate(
	ctx context.Context,
) ([]domain.LingeringGate, error) {
	ps, err := s.lingering.Gating(ctx)
	if err != nil || len(ps) == 0 {
		return nil, err
	}
	urls := make([]string, len(ps))
	for i, p := range ps {
		urls[i] = p.URL
	}
	tasks, err := s.linked.TasksForURLs(ctx, urls)
	if err != nil {
		return nil, err
	}
	out := make([]domain.LingeringGate, len(ps))
	var failures []error
	for i, p := range ps {
		handler, handlerErr := s.lingeringHandler(ctx, p, tasks[p.URL])
		if handlerErr != nil {
			failures = append(failures, handlerErr)
			handler = domain.HandlerNone
		}
		out[i] = domain.LingeringGate{
			URL: p.URL, Number: p.Number, Reason: p.Reason, Handler: handler,
		}
	}
	return out, errors.Join(failures...)
}

// lingeringHandler is what handles one lingering pull request: for a pull
// request linked to a task, or on a task's own branch, the task's active job;
// otherwise the repair job queued at this head, or the repair routine's state.
func (s *JobService) lingeringHandler(
	ctx context.Context,
	p domain.LingeringPullRequest,
	taskIDs []uuid.UUID,
) (string, error) {
	if len(taskIDs) > 0 || strings.HasPrefix(p.Branch, factoryTaskBranch) {
		return s.taskHandler(ctx, taskIDs)
	}
	last, err := s.jobs.LastForRoutine(ctx, p.RepoID, domain.RedPRRoutine)
	if err != nil && !errors.Is(err, database.ErrResourceNotFound) {
		return "", err
	}
	if last != nil && !last.Status.Finished() && last.AlertKey == lingeringAlertKey(p) {
		return domain.HandlerFixJob, nil
	}
	routine, err := s.routines.Get(ctx, p.RepoID, domain.RedPRRoutine)
	if errors.Is(err, database.ErrResourceNotFound) {
		return domain.HandlerRoutineOff, nil
	}
	if err != nil {
		return "", err
	}
	if !routine.Enabled {
		return domain.HandlerRoutineOff, nil
	}
	return domain.HandlerNone, nil
}

// taskHandler is the handler of a task's pull request: its active job, a fix job
// when the board queued it for the pull request.
func (s *JobService) taskHandler(
	ctx context.Context,
	taskIDs []uuid.UUID,
) (string, error) {
	for _, id := range taskIDs {
		jobs, err := s.jobs.ByTask(ctx, id)
		if err != nil {
			return "", err
		}
		for i := range jobs {
			switch {
			case jobs[i].Status.Finished():
			case jobs[i].CreatedBy == conflictAuthor:
				return domain.HandlerFixJob, nil
			default:
				return domain.HandlerTaskJob, nil
			}
		}
	}
	return domain.HandlerNone, nil
}
