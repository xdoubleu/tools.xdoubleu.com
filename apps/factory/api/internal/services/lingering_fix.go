package services

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/apps/factory/api/internal/routines"
	"tools.xdoubleu.com/kit/api/database"
)

const (
	// factoryTaskBranch starts a factory task's branch; a PR linked to a task is
	// the task's to fix too, while unlinked PRs go to red-pr-repair.
	factoryTaskBranch = "agent/t"
	// factoryBotSuffix ends the login of the factory's GitHub App.
	factoryBotSuffix = "-factory[bot]"
	// lingeringActor files the task of a pull request nobody could fix.
	lingeringActor = "lingering"
	// routineFoundLabel marks a task an unattended agent found.
	routineFoundLabel = "routine-found"
)

// pushable is whether the host may push a fix to the head branch of a pull
// request its author opened: Dependabot, Renovate, the repo's owner or the
// factory's App, nobody else.
func pushable(author, owner string) bool {
	switch {
	case author == "":
		return false
	case strings.EqualFold(author, "dependabot[bot]"),
		strings.EqualFold(author, "renovate[bot]"),
		strings.EqualFold(author, owner):
		return true
	}
	return strings.HasSuffix(strings.ToLower(author), factoryBotSuffix)
}

// lingeringAlertKey is the alert key of the repair job of one pull request at
// one head.
func lingeringAlertKey(p domain.LingeringPullRequest) string {
	return "lingering:" + p.URL + "@" + p.HeadSHA
}

// fixLingering queues red-pr-repair for each lingering pull request of a repo
// that no task links and whose author the host may push for, once per head. A
// head it already tried, whose job has ended, gives up.
func (s *JobService) fixLingering(
	ctx context.Context,
	repo domain.Repo,
	ps []domain.LingeringPullRequest,
) error {
	var todo []domain.LingeringPullRequest
	for _, p := range ps {
		if p.Lingering && !strings.HasPrefix(p.Branch, factoryTaskBranch) &&
			pushable(p.Author, repo.Owner) {
			todo = append(todo, p)
		}
	}
	if len(todo) == 0 {
		return nil
	}
	urls := make([]string, len(todo))
	for i := range todo {
		urls[i] = todo[i].URL
	}
	linked, err := s.linked.TasksForURLs(ctx, urls)
	if err != nil {
		return err
	}
	todo = slices.DeleteFunc(todo, func(p domain.LingeringPullRequest) bool {
		return len(linked[p.URL]) > 0
	})
	if len(todo) == 0 {
		return nil
	}
	tried, err := s.lingering.Tried(ctx, repo.ID)
	if err != nil {
		return err
	}
	var failures []error
	for _, p := range todo {
		if tried[p.URL] == p.HeadSHA {
			if err = s.giveUpLingering(ctx, repo, p); err != nil {
				failures = append(failures, err)
			}
			continue
		}
		queued, queueErr := s.queueLingeringFix(ctx, repo, p)
		if queued && queueErr == nil {
			queueErr = s.lingering.MarkTried(ctx, p.URL, p.HeadSHA)
		}
		if queueErr != nil {
			failures = append(failures, queueErr)
		}
	}
	return errors.Join(failures...)
}

// queueLingeringFix queues red-pr-repair scoped to the pull request, with its
// url, head and reason as the alert. It reports whether a job was queued; the
// routine being off or busy queues none.
func (s *JobService) queueLingeringFix(
	ctx context.Context,
	repo domain.Repo,
	p domain.LingeringPullRequest,
) (bool, error) {
	routine, err := s.routines.Get(ctx, repo.ID, domain.RedPRRoutine)
	if errors.Is(err, database.ErrResourceNotFound) {
		return false, nil
	}
	if err != nil || !routine.Enabled {
		return false, err
	}
	alert, err := json.Marshal(map[string]any{
		"url": p.URL, "number": p.Number, "branch": p.Branch,
		"head": p.HeadSHA, "reason": p.Reason,
	})
	if err != nil {
		return false, err
	}
	_, err = s.routines.Create(ctx, routine, routines.GithubAuthor,
		lingeringAlertKey(p), string(alert))
	if errors.Is(err, domain.ErrConflict) {
		return false, nil
	}
	return err == nil, err
}

// giveUpLingering files one routine-found task for a pull request still
// lingering at the head a repair job was queued for, once that job has ended.
func (s *JobService) giveUpLingering(
	ctx context.Context,
	repo domain.Repo,
	p domain.LingeringPullRequest,
) error {
	last, err := s.jobs.LastForRoutine(ctx, repo.ID, domain.RedPRRoutine)
	if err != nil && !errors.Is(err, database.ErrResourceNotFound) {
		return err
	}
	if last != nil && !last.Status.Finished() {
		return nil
	}
	if err = s.lingering.MarkFailed(ctx, p.URL, p.HeadSHA); err != nil {
		return err
	}
	key := lingeringAlertKey(p)
	existing, err := s.tasks.Find(ctx, domain.TaskFilter{
		Query: key, Status: "", RepoID: nil, Label: routineFoundLabel,
		Signal: "",
	})
	if err != nil || len(existing) > 0 {
		return err
	}
	_, err = s.tasks.Create(ctx, newLingeringTask(repo, p, key),
		domain.Actor{
			Kind: domain.ActorAgent, ID: lingeringActor,
			Browser: false, Admin: false, Via: "",
		})
	return err
}

// newLingeringTask is the task for a pull request nobody could fix; its body
// ends with key, which finds it again.
func newLingeringTask(
	repo domain.Repo,
	p domain.LingeringPullRequest,
	key string,
) domain.Task {
	return domain.Task{
		ID: uuid.Nil, Number: 0, RepoID: repo.ID,
		Title: "Pull request " + p.URL + " still " + lingerWords(p.Reason),
		Body: "The pull request " + p.URL + " " + lingerWords(p.Reason) +
			" at head " + p.HeadSHA + " and the repair job queued for it left it " +
			"so. Fix it by hand or close it.\n\n" + repairRules(" `"+p.Branch+"`") +
			"\n\n(" + key + ")",
		Status: domain.StatusBacklog, Priority: domain.PriorityP2,
		Labels: []string{routineFoundLabel}, CreatedBy: "",
		CreatedAt: time.Time{}, UpdatedAt: time.Time{}, CommentCount: 0,
		PRURL: "", PRState: "", PRCI: "", PRReview: "", PRMergeable: "",
		PickupBlocked: "", MergeSHA: "", Deploy: "",
		DeployReason: "", Wait: nil,
		Signals: nil,
	}
}

func lingerWords(reason string) string {
	if reason == domain.LingerConflicting {
		return "conflicts with the base"
	}
	return "fails ci-pass or is held back by another failing check"
}
