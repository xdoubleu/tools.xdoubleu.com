package services

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
)

// prWaitAuthor sets a task's wait on its open pull request: a job parked it, and
// the poll that sees the merge moves it on.
const prWaitAuthor = "system:pull-request"

// prWaitText is the reason a task parked on a pull request shows on the board.
func prWaitText(prURL string) string {
	return "Pull request " + prURL + " waits to merge."
}

// announceReview tells Slack that a pull request needs the owner's review.
func (s *JobService) announceReview(
	ctx context.Context,
	taskID uuid.UUID,
	prURL string,
) {
	s.say.say(ctx, ":eyes: A pull request needs your review: "+prURL+
		" ("+s.taskLink(ctx, taskID)+")")
}

// parkOnPullRequest keeps a job's task In progress with a wait on its open pull
// request, so the poll that sees the merge moves it on. An auto-merging pull
// request is not waiting on a person, so the task does not go to In review. The
// task keeps no runner slot: the job has ended.
func (s *JobService) parkOnPullRequest(
	ctx context.Context,
	job *domain.Job,
	author, body string,
) error {
	err := s.finishTask(ctx, job.TaskID, author, body, domain.StatusInProgress)
	if err != nil {
		return err
	}
	jobs, err := s.jobs.ByTask(ctx, job.TaskID)
	if err != nil {
		return err
	}
	// Resumes and the first park carry over, so the bounds count the whole task.
	resumes := repairJobs(jobs)
	parkedAt := firstParkedAt(jobs, job.PRURL, s.now()).UTC()
	kind, id, _ := strings.Cut(prWaitAuthor, ":")
	return s.tasks.SetWait(ctx, job.TaskID, domain.WaitParams{
		Kind: domain.WaitPullRequest, TaskNumbers: nil, Text: prWaitText(job.PRURL),
		ReviewAt: nil, PRURL: job.PRURL, Branch: job.Branch, HeadSHA: "",
		ResumeCount: resumes, ParkedAt: &parkedAt,
	}, domain.Actor{
		Kind: domain.ActorKind(kind), ID: id, Browser: false, Admin: false, Via: "",
	})
}

// taskWaitsOnPullRequest reports whether a task is parked on prURL: In review, or
// carrying that pull request's wait (In progress, for an auto-merging one).
func taskWaitsOnPullRequest(task *domain.Task, prURL string) bool {
	if task.Status == domain.StatusInReview {
		return true
	}
	return task.Wait != nil && task.Wait.Kind == domain.WaitPullRequest &&
		task.Wait.PRURL == prURL
}
