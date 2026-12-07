package services

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
)

const (
	// retroAuthor creates the closing retro job of a task whose pull request
	// needed repairs; the job never moves its task.
	retroAuthor = "system:retro"
	// maxPRResumes is how many repair jobs a parked pull request gets before its
	// task goes to Needs you.
	maxPRResumes = 3
	// maxParkedFor is how long a task stays parked on its pull request without a
	// merge before it goes to Needs you.
	maxParkedFor = 6 * time.Hour
)

// retroAfterMergePrompt is the closing retro, run once the pull request merged.
const retroAfterMergePrompt = "The pull request merged, so the task is over. Do " +
	"not touch the repository, commit or push, and write no outcome file. Look " +
	"back on it, including the CI flakes, conflicts, rebases and repair attempts " +
	"after the pull request opened. List repeatable friction (a missing tool, a " +
	"gate you could not run, a CI failure the local gates missed, slow steps). " +
	"For each, search factory_list_tasks (open columns, label factory-retro and " +
	"again label factory-sandbox) and comment on a task with the same cause using " +
	"factory_comment_task. Only when none matches, file one with " +
	"factory_create_task, label factory-retro (never factory-sandbox), naming the " +
	"cause. File nothing when nothing is repeatable. Reply in one line."

// repairJobs is how many jobs repaired a task's pull request.
func repairJobs(jobs []models.Job) int {
	n := 0
	for i := range jobs {
		if jobs[i].CreatedBy == conflictAuthor {
			n++
		}
	}
	return n
}

// firstParkedAt is when the task first parked on prURL: the end of the oldest job
// that reported it, else now.
func firstParkedAt(jobs []models.Job, prURL string, now time.Time) time.Time {
	at := now
	for i := range jobs {
		if jobs[i].PRURL == prURL && jobs[i].FinishedAt != nil &&
			jobs[i].FinishedAt.Before(at) {
			at = *jobs[i].FinishedAt
		}
	}
	return at
}

// resumeParked resumes the session of a task parked on its open pull request when
// the required check failed or the pull request conflicts, and moves it to Needs
// you once it has been resumed maxPRResumes times or parked maxParkedFor without a
// merge. Pending or green CI leaves it parked.
func (s *JobService) resumeParked(
	ctx context.Context,
	job *models.Job,
	repo *models.Repo,
	status PullRequestStatus,
) error {
	task, err := s.tasks.Get(ctx, job.TaskID)
	if err != nil {
		return err
	}
	if task.Status != models.StatusWaiting || task.Wait == nil ||
		task.Wait.Kind != models.WaitPullRequest || task.Wait.PRURL != job.PRURL {
		return nil
	}
	jobs, err := s.jobs.ByTask(ctx, task.ID)
	if err != nil {
		return err
	}
	if len(jobs) == 0 || jobs[0].ID != job.ID || hasActive(jobs) {
		return nil
	}
	r := linkedReview{
		task: task, url: job.PRURL, repo: *repo, branch: job.Branch, status: status,
	}
	what := lingeringFix(r).what
	refusal := ""
	if n, ok := pullNumber(job.PRURL, repo); ok && what == "" {
		merged, msg, mergeErr := s.tryMerge(ctx, *repo, n, status)
		if merged {
			return nil
		}
		refusal = msg
		if mergeErr != nil {
			return mergeErr
		}
	}
	if task.Wait.ParkedAt != nil {
		if parked := s.now().Sub(*task.Wait.ParkedAt); parked >= maxParkedFor {
			return s.boundReached(ctx, task.ID, job.PRURL, "parked for "+
				parked.Truncate(time.Minute).String()+" without a merge", what, refusal)
		}
	}
	if what == "" {
		return nil
	}
	if n := task.Wait.ResumeCount; n >= maxPRResumes {
		return s.boundReached(ctx, task.ID, job.PRURL,
			"resumed "+strconv.Itoa(n)+" times without a merge", what, refusal)
	}
	return s.resolveLingering(ctx, r)
}

// boundReached moves a parked task to Needs you, with the last failure.
func (s *JobService) boundReached(
	ctx context.Context,
	taskID uuid.UUID,
	url, reason, what, refusal string,
) error {
	body := "The pull request " + url + " was " + reason + "."
	switch {
	case what != "":
		body += " It " + what + "."
	case refusal != "":
		body += " Merging it was refused by GitHub: " + refusal
	default:
		body += " Its last check did not fail."
	}
	return s.finishTask(ctx, taskID, systemAuthor, body, models.StatusNeedsYou)
}

// queueRetro queues the closing retro of a merged task whose pull request was
// repaired at least once: the retro resumes the newest session and moves nothing.
func (s *JobService) queueRetro(ctx context.Context, job *models.Job) error {
	jobs, err := s.jobs.ByTask(ctx, job.TaskID)
	if err != nil || repairJobs(jobs) == 0 {
		return err
	}
	for i := range jobs {
		if jobs[i].CreatedBy == retroAuthor {
			return nil
		}
	}
	i := indexWithSession(jobs)
	if i < 0 {
		return nil
	}
	_, err = s.jobs.Create(ctx, models.Job{
		AlertKey: "", AlertContext: "", SlackChannel: "", SlackThreadTS: "",
		ID: uuid.Nil, Kind: "", TaskID: job.TaskID, TaskNumber: 0, RepoID: job.RepoID,
		Harness: "", Model: "", Prompt: retroAfterMergePrompt, Status: "",
		Branch: job.Branch, SessionID: "", Outcome: "", ParentJobID: &jobs[i].ID,
		PRURL: "", RunnerID: nil, PRState: "", PRCI: "", PRReview: "",
		CreatedBy: retroAuthor, CreatedAt: time.Time{}, Routine: "", Limited: false,
		LimitResetsAt: nil, FinishedHarness: "", FinishedModel: "",
		StartedAt: nil, LastCheckIn: nil, FinishedAt: nil,
	})
	return err
}

// settleRetro comments a retro job's outcome on its task, which stays where it is.
func (s *JobService) settleRetro(ctx context.Context, job *models.Job, outcome string) {
	body := "Retro after the merge:\n\n" + strings.TrimSpace(outcome)
	_, _ = s.tasks.AddComment(ctx, job.TaskID, systemAuthor, body)
}
