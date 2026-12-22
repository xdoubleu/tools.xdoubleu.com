package services

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
)

const (
	// conflictAuthor creates the jobs that fix a lingering pull request of a
	// task: merge the base into a conflicting one, repair a red one.
	conflictAuthor = models.ConflictAuthor
	// mergeConflicting is PullRequestStatus.Mergeable for a conflict with the base.
	mergeConflicting = "conflicting"
	// mergeBlocked is PullRequestStatus.Mergeable for a green ci-pass held back by
	// another failing check.
	mergeBlocked = "blocked"
)

// conflictSignature identifies a conflict by the pull request's head: the same
// head again means the job left no new commit.
func conflictSignature(head string) string {
	return "conflict:" + head
}

// ciSignature identifies a red required check by the pull request's head.
func ciSignature(head string) string {
	return "ci:" + head
}

// repairRules are the steps every job that repairs a pull request follows: the
// work is committed on the job's own branch (the runner publishes only that
// branch, with no network for the agent) and the runner pushes it to the pull
// request's head branch; a build proves it even when lint or test cannot run,
// so CI decides the rest.
func repairRules(head string) string {
	return "Commit on the current job branch, never check out the pull request's " +
		"head branch" + head + " or make a new one" + mergeHead(head) + ": the " +
		"runner pushes the job branch to the pull request's own head branch (when " +
		"it may not, comment the exact steps on the pull request instead). When the " +
		"merge moved files (renames), run `go build ./...` in every touched Go " +
		"module before publishing, even if lint or test cannot run. When a gate " +
		"cannot run, say which in the outcome and publish anyway once the build passes."
}

// mergeHead tells a job to bring the pull request's head into the job branch.
func mergeHead(head string) string {
	if head == "" {
		return ""
	}
	return " (merge origin/" + strings.Trim(head, " `") + " into the job branch instead)"
}

// ciPrompt is what a job that repairs a pull request whose required check
// failed is told; it ends with the failure's signature.
func ciPrompt(url, head string) string {
	return "The required check ci-pass failed on the pull request " + url +
		". Find the failing job's logs (`gh run view --log-failed`), fix " +
		"the cause on the current branch, run the gates, commit, and write the " +
		"outcome again. The runner pushes a fast-forward. " + repairRules("") +
		" Your work continues until the pull request merges.\n\n(" + ciSignature(head) + ")"
}

// blockedPrompt is what a job that repairs a pull request is told when ci-pass
// passed but another check (a code-scanning alert) keeps it from merging.
func blockedPrompt(url, head string) string {
	return "The pull request " + url + " is green on ci-pass but cannot merge: " +
		"another check failed (`gh pr checks " + url + "`, and for CodeQL the " +
		"alerts at `gh api repos/{owner}/{repo}/code-scanning/alerts?" +
		"ref=refs/pull/{number}/merge`). Fix the cause on the current branch, run " +
		"the gates, commit, and write the outcome again. The runner pushes a " +
		"fast-forward. " + repairRules("") +
		" Your work continues until the pull request merges.\n\n(" +
		ciSignature(head) + ")"
}

// conflictPrompt is what a job that merges the base into a conflicting pull
// request is told; it ends with the conflict's signature.
func conflictPrompt(url, base, head string) string {
	return "The pull request " + url + " conflicts with " + base + ". Merge origin/" +
		base + " into the current branch (a merge, not a rebase: the runner pushes " +
		"a fast-forward), resolve the conflicts, take the base's version of " +
		"generated stubs (api/gen, web/lib/gen) and regenerate them with the " +
		"/local generators (`make proto/generate/local`, `npm run generate:local`), " +
		"run the gates, commit, and write the outcome again. " + repairRules("") +
		" Your work continues until the pull request merges.\n\n(" +
		conflictSignature(head) + ")"
}

// lingeringFix is what a task's pull request needs once no job is left to watch
// it: its signature and the prompt of the job, or "" when it needs nothing. A
// conflict goes before a red check; a red check counts only while armed.
func lingeringFix(r linkedReview) lingerFix {
	head := r.status.HeadSHA
	switch {
	case head == "":
		return lingerFix{sig: "", prompt: "", what: ""}
	case r.status.Mergeable == mergeConflicting:
		return lingerFix{
			sig:    conflictSignature(head),
			prompt: conflictPrompt(r.url, r.repo.DefaultBranch, head),
			what:   "conflicts with " + r.repo.DefaultBranch,
		}
	case r.status.Armed && r.status.Mergeable == mergeBlocked:
		return lingerFix{
			sig: ciSignature(head), prompt: blockedPrompt(r.url, head),
			what: "is held back by a failing check",
		}
	case r.status.Armed && r.status.RequiredCI == "failing":
		return lingerFix{
			sig: ciSignature(head), prompt: ciPrompt(r.url, head), what: "fails ci-pass",
		}
	}
	return lingerFix{sig: "", prompt: "", what: ""}
}

// lingerFix is a signature, the prompt of the job that fixes it and what is wrong.
type lingerFix struct{ sig, prompt, what string }

// resolveLingering queues a job on the branch of a task's pull request that
// conflicts with the base or fails ci-pass once no job is left to watch it,
// including a task started outside the factory that has no job yet; while a job
// runs on that branch it is nudged with the fix instead. A second such state at
// the same head, which the last such job left unresolved, moves the task to
// Needs you instead.
func (s *JobService) resolveLingering(ctx context.Context, r linkedReview) error {
	fix := lingeringFix(r)
	sig, prompt, what := fix.sig, fix.prompt, fix.what
	if sig == "" {
		return nil
	}
	task, err := s.tasks.read.Get(ctx, r.task.ID)
	if err != nil || !taskWaitsOnPullRequest(task, r.url) {
		return nil //nolint:nilerr // a task that is gone is not a failure
	}
	jobs, err := s.jobs.read.ByTask(ctx, task.ID)
	if err != nil || (len(jobs) > 0 && jobs[0].Branch != r.branch) {
		return err
	}
	if hasActive(jobs) {
		return s.nudgeRunning(ctx, jobs, fix)
	}
	if len(jobs) > 0 && jobs[0].CreatedBy == conflictAuthor &&
		strings.Contains(jobs[0].Prompt, sig) {
		return s.finishTask(ctx, task.ID, systemAuthor,
			"The pull request "+r.url+" still "+what+
				" and the job that tried to fix it left no new commit ("+sig+").",
			models.StatusNeedsYou)
	}
	var parent *uuid.UUID
	if i := indexWithSession(jobs); i >= 0 {
		parent = &jobs[i].ID
	} else {
		prompt = promptFor(task) + "\n\n" + prompt
	}
	repoID := r.repo.ID
	if len(jobs) > 0 {
		repoID = jobs[0].RepoID
	}
	if _, err = s.jobs.queue.Create(ctx, models.Job{
		AlertKey: "", AlertContext: "", SlackChannel: "", SlackThreadTS: "",
		ID: uuid.Nil, Kind: "", TaskID: task.ID, TaskNumber: 0, RepoID: repoID,
		Harness: "", Model: "", Prompt: prompt, Status: "", Branch: r.branch,
		SessionID: "", Outcome: "", ParentJobID: parent, PRURL: "", RunnerID: nil,
		PRState: "", PRCI: "", PRReview: "", CreatedBy: conflictAuthor,
		CreatedAt: time.Time{}, Routine: "", Limited: false, LimitResetsAt: nil,
		FinishedHarness: "", FinishedModel: "",
		StartedAt: nil, LastCheckIn: nil, FinishedAt: nil,
	}); err != nil {
		return err
	}
	return s.finishTask(ctx, task.ID, systemAuthor,
		"The pull request "+r.url+" "+what+
			" and no job is working on it; a job fixes it on its branch.",
		models.StatusInProgress)
}

// nudgeRunning queues the fix as a nudge on the task's running job on the
// pull request's branch, unless that fix was already queued for it.
func (s *JobService) nudgeRunning(
	ctx context.Context,
	jobs []models.Job,
	fix lingerFix,
) error {
	for i := range jobs {
		if jobs[i].Status == models.JobRunning {
			_, err := s.jobs.queue.SetNudge(ctx, jobs[i].ID, fix.prompt, fix.sig)
			return err
		}
	}
	return nil
}

// indexWithSession is the index of the newest job that has a harness session to
// resume, or -1.
func indexWithSession(jobs []models.Job) int {
	for i := range jobs {
		if jobs[i].SessionID != "" {
			return i
		}
	}
	return -1
}
