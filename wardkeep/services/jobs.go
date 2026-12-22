package services

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/storage"
)

const (
	// LostAfter is how long a running job may stay silent before it is lost.
	LostAfter = 5 * time.Minute

	maxSlugLen = 30
	// systemAuthor signs the comments the factory writes itself.
	systemAuthor = "system:factory"
)

type JobService struct {
	jobs   jobRoles
	tasks  taskRoles
	repos  RepoStore
	events JobEventStore
	// accounts is nil when jobs get no agent account of their own.
	accounts JobAccounts
	// github holds nothing while no GitHub App is set up.
	github *GitHubRef
	// release is the commit the running deployment was built from.
	release   string
	deploys   *deployCache
	now       func() time.Time
	say       notices
	runners   RunnerStore
	settings  SettingsStore
	linked    LinkedPullRequestStore
	lingering LingeringPullRequestStore
	routines  RoutineStore
	chats     ChatJobs
	// ciAgreements compares local-ci with ci-pass.
	ciAgreements CIAgreementStore
	// imageDigest is nil when parked tasks are never resumed.
	imageDigest DigestSource
	// threads is nil when alerts post nothing to Slack.
	threads Threads
	// setup is nil when setup failures are reported nowhere.
	setup SetupReporter
	// alertedOffline is the queued job the offline-runner notice was last sent for,
	// so one waiting job is announced once.
	// wake ends a held ClaimJob when claimable work appears.
	wake           *wakeup
	offlineMu      sync.Mutex
	alertedOffline uuid.UUID
	alertedStalled uuid.UUID
}

// ClaimedJob is a job with the repo it runs against.
type ClaimedJob struct {
	Job  models.Job
	Repo models.Repo
	// MCPClientID and MCPClientSecret are the job's own agent account, when it has one.
	MCPClientID     string
	MCPClientSecret string
	// ResumeSessionID is the harness session to continue, for a Reply's job.
	ResumeSessionID string
	// ChatID is set when the job is a chat session's: the runner bridges it to a
	// harness session instead of running a prompt.
	ChatID uuid.UUID
	// LocalBranch is set when the job's task was handed off from a chat on this
	// runner, whose clone may hold the branch.
	LocalBranch bool
}

func conflict(msg string) error {
	return &domainError{kind: ErrConflict, msg: msg}
}

// slug lower-cases a title into [a-z0-9-], collapsing runs and trimming dashes.
func slug(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := b.String()
	out = strings.TrimRight(out[:min(len(out), maxSlugLen)], "-")
	if out == "" {
		return "task"
	}
	return out
}

// branchFor is the agent/t<number>-<slug> branch a task's jobs commit to.
func branchFor(task *models.Task) string {
	return "agent/t" + strconv.FormatInt(task.Number, 10) + "-" + slug(task.Title)
}

// branchOf is the branch a task's job works on: the local branch of a task handed
// off from a chat, else the task's own.
func (s *JobService) branchOf(ctx context.Context, task *models.Task) string {
	if _, branch, err := s.tasks.pickup.Pin(ctx, task.ID); err == nil && branch != "" {
		return branch
	}
	return branchFor(task)
}

// promptFor freezes what the agent is told: the task as it stands. The runner
// adds its own preamble.
func promptFor(task *models.Task) string {
	var b strings.Builder
	b.WriteString("# Task: " + task.Title + "\n\n" + strings.TrimSpace(task.Body))
	return b.String()
}

// Run queues a job for a task and moves the task to In progress. Only a human
// admin in a browser may run a task, as for Ready. A task whose title or body holds
// text that isn't rendered (an HTML comment, an invisible character) is refused:
// an agent could have put instructions there the owner never saw.
func (s *JobService) Run(
	ctx context.Context,
	actor models.Actor,
	taskID uuid.UUID,
) (*models.Job, error) {
	if !actor.IsBrowserAdmin() {
		return nil, forbidden("only a human admin in a browser session can run a task")
	}
	task, err := s.tasks.read.Get(ctx, taskID)
	if err != nil {
		return nil, err
	}
	repo, err := s.repos.Get(ctx, task.RepoID)
	if err != nil {
		return nil, err
	}
	if err = activeRepo(repo); err != nil {
		return nil, err
	}
	existing, err := s.jobs.read.ByTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	for i := range existing {
		if !existing[i].Status.Finished() {
			return nil, conflict("this task already has a job queued or running")
		}
	}

	if err = checkRenderable(task.Title, task.Body); err != nil {
		return nil, err
	}
	if err = s.requireCovered(ctx, repo); err != nil {
		return nil, err
	}

	job, err := s.jobs.queue.Create(ctx, models.Job{
		AlertKey: "", AlertContext: "", SlackChannel: "", SlackThreadTS: "",
		ID: uuid.Nil, Kind: "", TaskID: taskID, TaskNumber: 0, Routine: "", RepoID: repo.ID,
		Harness: "", Model: "",
		Prompt: promptFor(task), Status: "", Branch: s.branchOf(ctx, task),
		SessionID: "", Outcome: "", ParentJobID: nil, PRURL: "", RunnerID: nil,
		PRState: "", PRCI: "", PRReview: "", CreatedBy: actor.String(),
		CreatedAt: time.Time{}, Limited: false, LimitResetsAt: nil,
		FinishedHarness: "", FinishedModel: "",
		StartedAt: nil, LastCheckIn: nil, FinishedAt: nil,
	})
	if err != nil {
		return nil, err
	}
	if _, err = moveStage(
		ctx, s.tasks.stages, taskID, models.StatusInProgress); err != nil {
		return nil, err
	}
	return job, nil
}

// FinishedTasks returns those of the given tasks whose job directories on the
// runner can go: Done or gone ones, and Testing ones that opened a pull request
// (a Testing task's PR has merged). A task without a PR keeps its directory until
// Done.
func (s *JobService) FinishedTasks(
	ctx context.Context,
	ids []uuid.UUID,
) ([]uuid.UUID, error) {
	statuses, err := s.tasks.pickup.Statuses(ctx, ids)
	if err != nil {
		return nil, err
	}
	withPR, err := s.jobs.pulls.WithPullRequest(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := []uuid.UUID{}
	for _, id := range ids {
		status, ok := statuses[id]
		if !ok || status == models.StatusDone ||
			(status == models.StatusTesting && withPR[id]) {
			out = append(out, id)
		}
	}
	return out, nil
}

// Stop cancels the task's queued or running job and parks the task in Needs you.
// A running job's runner learns of it on its next check-in, which no longer finds
// the job running. Only a human admin in a browser may stop, as for Run.
func (s *JobService) Stop(
	ctx context.Context,
	actor models.Actor,
	taskID uuid.UUID,
) (*models.Job, error) {
	if !actor.IsBrowserAdmin() {
		return nil, forbidden("only a human admin in a browser session can stop a job")
	}
	if _, err := s.tasks.read.Get(ctx, taskID); err != nil {
		return nil, err
	}
	job, err := s.jobs.queue.CancelForTask(ctx, taskID)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, conflict("this task has no queued or running job")
	}
	if err != nil {
		return nil, err
	}
	s.revokeAccount(ctx, job.ID)
	body := "Job stopped by " + actor.String() + "."
	if job.StartedAt != nil {
		body += " Its branch `" + job.Branch + "` may hold partial work on the Mac."
	}
	if err = s.finishTask(
		ctx, taskID, systemAuthor, body, models.StatusNeedsYou,
	); err != nil {
		return nil, err
	}
	return job, nil
}

// CancelForTask ends the task's queued or running job without moving the task, for
// a task that no longer needs it. A task with no active job is not an error.
func (s *JobService) CancelForTask(ctx context.Context, taskID uuid.UUID) error {
	job, err := s.jobs.queue.CancelForTask(ctx, taskID)
	if errors.Is(err, storage.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	s.revokeAccount(ctx, job.ID)
	return nil
}

// PrepareClaim does the bookkeeping a claim starts with: it checks the harness and
// model, marks lost jobs, records the runner's slots and picks up Ready tasks. A
// runner polling for a job calls it once, then ClaimQueued on each poll.
func (s *JobService) PrepareClaim(
	ctx context.Context,
	runnerID uuid.UUID,
	maxJobs int,
	harness models.Harness,
	model string,
) error {
	if !harness.Valid() {
		return badRequest("invalid harness")
	}
	if err := checkModel(harness, strings.TrimSpace(model)); err != nil {
		return err
	}
	if err := s.ExpireLost(ctx); err != nil {
		return err
	}
	// Best effort: a failure here leaves the queue as it was, and the next claim
	// looks again.
	_ = s.runners.SetMaxJobs(ctx, runnerID, max(maxJobs, 1))
	_ = s.pickUp(ctx)
	return nil
}

// ClaimQueued starts the oldest queued job, or returns nil when there is none or
// the runner already runs maxJobs (below 1 means 1), and records the harness and
// model the runner runs it on.
func (s *JobService) ClaimQueued(
	ctx context.Context,
	runnerID uuid.UUID,
	maxJobs int,
	harness models.Harness,
	model string,
) (*ClaimedJob, error) {
	model = strings.TrimSpace(model)
	if claimed, err := s.claimChat(ctx, runnerID); claimed != nil || err != nil {
		return claimed, err
	}
	// A Claude job claimed in a limit would only fail the same way.
	until, limitErr := s.jobs.state.ActiveLimit(ctx)
	if limitErr != nil {
		return nil, limitErr
	}
	job, err := s.jobs.queue.Claim(
		ctx, runnerID, max(maxJobs, 1), harness, model, until != nil,
	)
	if errors.Is(err, storage.ErrNotFound) ||
		errors.Is(err, storage.ErrConflict) {
		return nil, nil //nolint:nilnil // no job is an answer, not an error
	}
	if err != nil {
		return nil, err
	}
	// A resumed task waits in Ready with its job queued; it is In progress once a
	// runner holds the job.
	if err = s.startQueuedTask(ctx, job); err != nil {
		return nil, err
	}
	// The claim may leave a slot free for the next Ready task.
	_ = s.pickUp(ctx)
	repo, err := s.repos.Get(ctx, job.RepoID)
	if err != nil {
		return nil, err
	}
	localBranch, err := s.pinnedHere(ctx, job, runnerID)
	if err != nil {
		return nil, err
	}
	resume := ""
	if job.ParentJobID != nil {
		parent, parentErr := s.jobs.read.Get(ctx, *job.ParentJobID)
		if parentErr != nil {
			return nil, parentErr
		}
		resume = parent.SessionID
	}
	claimed := &ClaimedJob{Job: *job, Repo: *repo, MCPClientID: "", MCPClientSecret: "",
		ResumeSessionID: resume, ChatID: uuid.Nil, LocalBranch: localBranch}
	if s.accounts != nil {
		if err = s.issueAccount(ctx, claimed, runnerID); err != nil {
			return nil, err
		}
	}
	s.threadReply(ctx, job, ":hourglass_flowing_sand: The routine started.")
	return claimed, nil
}

// pinnedHere says the job's task is pinned to this runner, whose chat clone may
// hold the job's branch.
func (s *JobService) pinnedHere(
	ctx context.Context,
	job *models.Job,
	runnerID uuid.UUID,
) (bool, error) {
	if job.TaskID == uuid.Nil {
		return false, nil
	}
	pinned, branch, err := s.tasks.pickup.Pin(ctx, job.TaskID)
	if err != nil {
		return false, err
	}
	return pinned == runnerID && branch == job.Branch, nil
}

// PinnedWait is how long a task's job may wait for the runner holding its branch
// to come back before the task goes to Needs you.
const PinnedWait = 10 * time.Minute

// expirePinned parks the tasks whose queued job waits for a runner that is gone.
func (s *JobService) expirePinned(ctx context.Context) error {
	expired, err := s.jobs.queue.ExpirePinned(ctx, s.now().Add(-PinnedWait))
	if err != nil {
		return err
	}
	var failures []error
	for i := range expired {
		body := "This task was handed off from a chat on a runner that has not been " +
			"seen for " + PinnedWait.String() + ", so its job was cancelled. Its " +
			"branch `" + expired[i].Branch + "` is only on that Mac: bring the " +
			"runner back and move the task to Ready again."
		failures = append(failures, s.finishTask(
			ctx, expired[i].TaskID, systemAuthor, body, models.StatusNeedsYou))
	}
	return errors.Join(failures...)
}

// claimChat hands the runner a chat session pinned to it that no one has taken
// over yet. Its job is running since the session started, so it holds a slot
// already and the runner's cap does not apply.
func (s *JobService) claimChat(
	ctx context.Context,
	runnerID uuid.UUID,
) (*ClaimedJob, error) {
	if s.chats == nil {
		return nil, nil //nolint:nilnil // the local board has no chat sessions
	}
	session, err := s.chats.ClaimFor(ctx, runnerID)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, nil //nolint:nilnil // no chat is an answer, not an error
	}
	if err != nil {
		return nil, err
	}
	job, err := s.jobs.read.Get(ctx, session.JobID)
	if err != nil {
		return nil, err
	}
	// A repo-less chat claims with an empty repo until one is attached.
	var repo models.Repo
	if session.RepoID != uuid.Nil {
		found, repoErr := s.repos.Get(ctx, session.RepoID)
		if repoErr != nil {
			return nil, repoErr
		}
		repo = *found
	}
	// The account reads the session's task, when it has one.
	job.TaskID = session.TaskID
	claimed := &ClaimedJob{Job: *job, Repo: repo, MCPClientID: "", MCPClientSecret: "",
		ResumeSessionID: "", ChatID: session.ID, LocalBranch: false}
	if s.accounts != nil {
		if err = s.issueAccount(ctx, claimed, runnerID); err != nil {
			return nil, err
		}
	}
	return claimed, nil
}

// CheckIn records that the job is alive. It reports stop when the job is no
// longer running, so the runner abandons it, and the nudge queued for it, if any.
func (s *JobService) CheckIn(
	ctx context.Context,
	id uuid.UUID,
	sessionID string,
) (bool, string, error) {
	nudge, err := s.jobs.queue.CheckIn(ctx, id, sessionID)
	if errors.Is(err, storage.ErrNotFound) {
		return true, "", nil
	}
	return false, nudge, err
}

// alreadyFixed reports whether the outcome has an "Already-fixed:" line: the agent
// found nothing left to change, so there is no branch for the owner to look at.
func alreadyFixed(outcome string) bool {
	for l := range strings.SplitSeq(outcome, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "Already-fixed:") {
			return true
		}
	}
	return false
}

// Complete finishes a running job and comments its outcome on the task. A
// succeeded job that opened a pull request of its own repo moves the task to In
// review, with the link; a succeeded job whose outcome has an Already-fixed: line
// moves it to Done; any other job moves it to Needs you, because the branch is
// then only in the Mac's clone. A pull request link is kept for a failed job
// too, so an open PR is never orphaned. Only the runner that claimed the job may
// complete it.
func (s *JobService) Complete(
	ctx context.Context,
	runnerID uuid.UUID,
	id uuid.UUID,
	succeeded bool,
	outcome, sessionID, prURL string,
	limited bool,
	limitResetsAt *time.Time,
) (*models.Job, error) {
	// A job a usage limit stopped did not succeed, whatever the runner says.
	succeeded = succeeded && !limited
	status := models.JobFailed
	if succeeded {
		status = models.JobSucceeded
	}
	outcome = strings.TrimSpace(outcome)
	if utf8.RuneCountInString(outcome) > maxCommentLen {
		outcome = string([]rune(outcome)[:maxCommentLen])
	}
	// An environment fault is the runner's, not Claude's: it holds no limit.
	envFault := limited && isEnvFault(outcome)
	limited = limited && !envFault
	prURL, note := s.checkedPullRequest(ctx, id, strings.TrimSpace(prURL))
	resetsAt := plausibleReset(limitResetsAt, time.Now())
	job, err := s.jobs.queue.Complete(ctx, id, status, outcome, sessionID, prURL, runnerID,
		limited, resetsAt)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, conflict("the job is no longer running")
	}
	if err != nil {
		return nil, err
	}
	s.revokeAccount(ctx, job.ID)
	if outcome == "" {
		outcome = "(the agent wrote no outcome)"
	}
	if job.IsRoutine() {
		s.endRoutine(ctx, job, succeeded, outcome)
		return job, nil
	}
	if job.CreatedBy == retroAuthor {
		s.settleRetro(ctx, job, outcome)
		return job, nil
	}
	if err = s.settleCompletedTask(
		ctx, job, runnerID, succeeded, status, outcome, note, prURL, limited, envFault,
	); err != nil {
		return nil, err
	}
	return job, nil
}

// settleCompletedTask comments a completed job's outcome and moves its task
// where the job leaves it: In review or Waiting on a pull request, Done for an
// already-fixed one, Needs you otherwise.
func (s *JobService) settleCompletedTask(
	ctx context.Context,
	job *models.Job,
	runnerID uuid.UUID,
	succeeded bool,
	status models.JobStatus,
	outcome, note, prURL string,
	limited, envFault bool,
) error {
	body, next := "Job "+string(status)+" on branch `"+job.Branch+"`",
		models.StatusNeedsYou
	if limited || envFault {
		var err error
		if body, next, err = s.stopped(ctx, job, envFault, prURL); err != nil {
			return err
		}
	}
	if !limited && !envFault && !succeeded {
		var err error
		if body, next, err = s.requeueTimedOut(ctx, job, outcome, body, next); err != nil {
			return err
		}
	}
	review, park := false, false
	if prURL != "" {
		body += ", pull request: " + prURL
		if succeeded {
			// A repo that requires review leaves the pull request for the owner;
			// otherwise the task stays In progress, parked on it until the
			// auto-merge lands.
			var err error
			next, park = models.StatusInReview, true
			if review, err = s.pullRequestOutcome(ctx, job.RepoID); err != nil {
				return err
			}
		}
	} else if succeeded && alreadyFixed(outcome) {
		next = models.StatusDone
	}
	body += ":\n\n" + outcome + note
	author := "runner:" + runnerID.String()
	var err error
	if park && !review {
		err = s.parkOnPullRequest(ctx, job, author, body)
	} else {
		err = s.finishTask(ctx, job.TaskID, author, body, next)
	}
	if err != nil {
		return err
	}
	s.announceEnd(ctx, job, succeeded, prURL, outcome, review)
	return nil
}

// pullRequestOutcome reports whether a succeeded job's open pull request needs a
// human review (In review); otherwise its task stays In progress, parked on the
// pull request until it merges.
func (s *JobService) pullRequestOutcome(
	ctx context.Context,
	repoID uuid.UUID,
) (bool, error) {
	repo, err := s.repos.Get(ctx, repoID)
	if err != nil {
		return false, err
	}
	return repo.RequireReview, nil
}

// stopped words a job a usage limit or an environment fault stopped, and
// requeues its task unless it opened a pull request.
func (s *JobService) stopped(
	ctx context.Context,
	job *models.Job,
	envFault bool,
	prURL string,
) (string, models.Status, error) {
	body := "Job stopped by Claude's usage limit on branch `" + job.Branch + "`"
	wait := " continues by itself once the limit lifts" +
		limitUntil(job.LimitResetsAt) + "."
	if envFault {
		body = "Job handed back by a runner environment fault on branch `" +
			job.Branch + "`"
		wait = " runs once the runner's environment is back."
	}
	if prURL != "" {
		return body, models.StatusNeedsYou, nil
	}
	requeued, err := s.requeueLimited(ctx, job, envFault)
	if err != nil {
		return body, models.StatusNeedsYou, err
	}
	if !requeued && envFault {
		return body + "\n\nThe runner's environment failed " +
				strconv.Itoa(maxEnvRequeues) + " jobs in a row, so the task stops " +
				"waiting for it: fix the runner, then move the task to Ready.",
			models.StatusNeedsYou, nil
	}
	if !requeued {
		return body, models.StatusNeedsYou, nil
	}
	return body + "\n\nThe task is queued again and" + wait, models.StatusInProgress, nil
}

// envFaultPrefix leads the outcome a runner reports for a job its own
// environment handed back (a dead Nix store, a VM that would not start).
const envFaultPrefix = "Runner environment fault: "

// isEnvFault reports whether an outcome is a runner environment fault's.
func isEnvFault(outcome string) bool {
	return strings.HasPrefix(outcome, envFaultPrefix)
}

// maxLimitRequeues is how many limited jobs in a row a task may have before it
// stops waiting and goes to Needs you.
const maxLimitRequeues = 10

// maxEnvRequeues is how many jobs in a row a runner's environment fault may
// hand back before the task goes to Needs you: a fault the runner cannot clear
// by itself would otherwise requeue it for good.
const maxEnvRequeues = 5

// limitContinuation is a continuing job's prompt: its session has the rest.
const limitContinuation = "The usage limit has lifted, or this task is continuing on " +
	"another harness. Carry on where you stopped, and write the outcome when you " +
	"are done."

// requeueLimited queues a job that continues the limited one on the same branch,
// resuming its session when it has one, so the task waits out the limit in the
// queue. It reports false, leaving the task for the owner, when the task has been
// limited too many times in a row or its state can't continue.
func (s *JobService) requeueLimited(
	ctx context.Context,
	job *models.Job,
	envFault bool,
) (bool, error) {
	jobs, err := s.jobs.read.ByTask(ctx, job.TaskID)
	if err != nil {
		return false, err
	}
	streak, limit := 0, maxLimitRequeues
	var since time.Time
	if envFault {
		limit = maxEnvRequeues
		if since, err = s.envFaultsSince(ctx, job.TaskID); err != nil {
			return false, err
		}
	}
	for i := range jobs {
		if envFault && !since.IsZero() && !jobs[i].CreatedAt.After(since) {
			break
		}
		if envFault && !isEnvFault(jobs[i].Outcome) ||
			!envFault && !jobs[i].Limited {
			break
		}
		streak++
	}
	if streak >= limit {
		return false, nil
	}
	return s.queueContinuation(ctx, job, models.LimitRequeueAuthor, limitContinuation)
}

// envFaultsSince is when a human last moved the task to Ready after the runner
// fixed it: faults before it no longer count. Zero when none did.
func (s *JobService) envFaultsSince(
	ctx context.Context,
	taskID uuid.UUID,
) (time.Time, error) {
	comments, err := s.tasks.read.Comments(ctx, taskID)
	if err != nil {
		return time.Time{}, err
	}
	var since time.Time
	for i := range comments {
		if comments[i].Author == models.EnvFaultResetAuthor &&
			comments[i].CreatedAt.After(since) {
			since = comments[i].CreatedAt
		}
	}
	return since, nil
}

// queueContinuation queues a job that carries on the given one's task on its
// branch, resuming its session when it has one.
func (s *JobService) queueContinuation(
	ctx context.Context,
	job *models.Job,
	author, continuation string,
) (bool, error) {
	prompt, parent := job.Prompt, (*uuid.UUID)(nil)
	if job.SessionID != "" {
		prompt, parent = continuation, &job.ID
	}
	_, err := s.jobs.queue.Create(ctx, models.Job{
		AlertKey: "", AlertContext: "", SlackChannel: "", SlackThreadTS: "",
		ID:              uuid.Nil,
		Kind:            "",
		TaskID:          job.TaskID,
		TaskNumber:      0,
		Routine:         "",
		RepoID:          job.RepoID,
		Harness:         "",
		Model:           "",
		Prompt:          prompt,
		Status:          "",
		Branch:          job.Branch,
		SessionID:       "",
		Outcome:         "",
		ParentJobID:     parent,
		PRURL:           "",
		RunnerID:        nil,
		PRState:         "",
		PRCI:            "",
		PRReview:        "",
		CreatedBy:       author,
		CreatedAt:       time.Time{},
		StartedAt:       nil,
		Limited:         false,
		LimitResetsAt:   nil,
		FinishedHarness: "",
		FinishedModel:   "",
		LastCheckIn:     nil,
		FinishedAt:      nil,
	})
	return err == nil, err
}

// timeoutPrefix leads the outcome a runner reports for a job that ran out of time.
const timeoutPrefix = "Timed out after "

// timeoutRetried is the comment line of a task whose timed-out job was requeued.
const timeoutRetried = "\n\nThe job timed out. The task is queued again and " +
	"continues from the branch."

// timeoutContinuation is a retry job's prompt: its session has the rest.
const timeoutContinuation = "The previous run timed out. Its commits are on the " +
	"branch, and no pull request is open yet. Carry on where you stopped, " +
	"keep each gate run short, and write the outcome when you are done."

// requeueTimedOut returns the comment and column of a task whose job timed out:
// queued again when a retry was queued, else as given.
func (s *JobService) requeueTimedOut(
	ctx context.Context,
	job *models.Job,
	outcome, body string,
	next models.Status,
) (string, models.Status, error) {
	retried, err := s.retryTimeout(ctx, job, outcome)
	if err != nil || !retried {
		return body, next, err
	}
	return body + timeoutRetried, models.StatusInProgress, nil
}

// retryTimeout queues one more job for a task whose job timed out, so a slow run
// does not land on the owner. A job that is itself a timeout retry is not
// retried again.
func (s *JobService) retryTimeout(
	ctx context.Context,
	job *models.Job,
	outcome string,
) (bool, error) {
	if !strings.HasPrefix(outcome, timeoutPrefix) ||
		job.CreatedBy == models.TimeoutRetryAuthor {
		return false, nil
	}
	return s.queueContinuation(ctx, job, models.TimeoutRetryAuthor, timeoutContinuation)
}

// maxLimitAhead bounds a reset time worth keeping: weekly caps are the longest.
const maxLimitAhead = 15 * 24 * time.Hour

// plausibleReset is a runner's reset time if it is in the coming fifteen days, else
// nil: the header must not show a nonsense time.
func plausibleReset(at *time.Time, now time.Time) *time.Time {
	if at == nil || at.Before(now.Add(-time.Minute)) || at.After(now.Add(maxLimitAhead)) {
		return nil
	}
	utc := at.UTC()
	return &utc
}

// limitUntil is " (until <time>)" for a known reset, else nothing.
func limitUntil(at *time.Time) string {
	if at == nil {
		return ""
	}
	return " (until " + at.UTC().Format("2006-01-02 15:04 MST") + ")"
}

// ActiveLimit is when the latest Claude usage limit lifts, nil if none is in force.
func (s *JobService) ActiveLimit(ctx context.Context) (*time.Time, error) {
	return s.jobs.state.ActiveLimit(ctx)
}

// announceEnd tells Slack only when a job's end needs the owner: a runner fault, a
// failure, a task left in Needs you, or a pull request held for review. A pull
// request the factory auto-merges, a usage limit that lifts on its own and an
// already-fixed task stay quiet; the board shows them. Only the task's title, a
// link and the outcome's first line leave; none of the job's log or diff does.
func (s *JobService) announceEnd(
	ctx context.Context,
	job *models.Job,
	succeeded bool,
	prURL, outcome string,
	review bool,
) {
	switch {
	case review && succeeded && prURL != "":
		s.announceReview(ctx, job.TaskID, prURL)
	case isEnvFault(outcome):
		s.say.say(ctx, ":wrench: "+escape(firstLine(outcome))+
			" ("+s.taskLink(ctx, job.TaskID)+")")
	case job.Limited, succeeded && prURL != "", succeeded && alreadyFixed(outcome):
	case succeeded:
		s.say.say(ctx, ":warning: A job finished with no pull request for "+
			s.taskLink(ctx, job.TaskID)+", which needs you: "+escape(firstLine(outcome)))
	default:
		s.say.say(ctx, ":x: A job failed on "+s.taskLink(ctx, job.TaskID)+": "+
			escape(firstLine(outcome)))
	}
}

// taskLink is the task as a Slack link, or plain words when it can't be read.
func (s *JobService) taskLink(ctx context.Context, taskID uuid.UUID) string {
	task, err := s.tasks.read.Get(ctx, taskID)
	if err != nil {
		return "a task"
	}
	return s.say.taskLink(task.Number, task.Title)
}

// checkedPullRequest keeps a reported pull request only if it is the job repo's
// own. A link it drops is mentioned on the task, and a failure to check never
// stops the job from completing: the link is dropped with a note instead.
func (s *JobService) checkedPullRequest(
	ctx context.Context,
	jobID uuid.UUID,
	prURL string,
) (string, string) {
	if prURL == "" {
		return "", ""
	}
	job, err := s.jobs.read.Get(ctx, jobID)
	if err != nil {
		return "", noteDropped("it could not be checked")
	}
	repo, err := s.repos.Get(ctx, job.RepoID)
	if err != nil {
		return "", noteDropped("it could not be checked")
	}
	if !ownPullRequest(prURL, repo) {
		return "", noteDropped("it is not a pull request of this repo")
	}
	return prURL, ""
}

func noteDropped(why string) string {
	return "\n\n(The runner reported a pull request link, left out because " + why + ".)"
}

// ExpireLost marks running jobs that stopped checking in as lost and settles their
// tasks: by their pull request, else queued again, else Needs you.
func (s *JobService) ExpireLost(ctx context.Context) error {
	// Whatever else fails, no ended job keeps a working secret.
	defer s.sweepAccounts(ctx)
	if s.chats != nil {
		// Best effort: a failed purge is tried again on the next sweep.
		_, _ = s.chats.PurgeClosed(ctx, s.now().Add(-ChatEventsKeptFor))
	}
	lost, err := s.jobs.queue.ExpireLost(ctx, s.now().Add(-LostAfter))
	if err != nil {
		return err
	}
	failures := []error{s.expirePinned(ctx)}
	for i := range lost {
		if lost[i].IsChat() {
			// Best effort: a session that already stopped has nothing to close.
			_, _ = s.chats.StopForJob(ctx, lost[i].ID,
				"The runner stopped checking in, so the chat was ended.")
			continue
		}
		if lost[i].IsRoutine() {
			s.say.say(ctx, ":x: Routine "+lost[i].Routine+
				" was lost: the runner stopped checking in.")
			continue
		}
		body := "Job lost: the runner stopped checking in. Its branch `" +
			lost[i].Branch + "` may hold partial work on the Mac."
		failures = append(failures, s.settleLost(ctx, &lost[i], body))
		s.say.say(ctx, ":x: A job was lost on "+s.taskLink(ctx, lost[i].TaskID)+
			": the runner stopped checking in.")
	}
	return errors.Join(failures...)
}

// autoPickupAuthor is who a job queued by auto pickup is attributed to.
const autoPickupAuthor = "system:auto-pickup"

// pickUp queues a job for the oldest highest-priority Ready task of a repo with auto
// pickup on, when nothing is queued, an online runner has a free slot and the
// board isn't paused. The
// Ready move was the approval, so the prompt is built from the text as it stood
// then, not the task's current text. The runner calling Claim is the online runner
// the job is for.
func (s *JobService) pickUp(ctx context.Context) error {
	// Best effort: the next claim looks again.
	_ = s.tasks.pickup.NoteAutoPickupOff(ctx)
	next, err := s.tasks.pickup.NextReady(ctx)
	if errors.Is(err, storage.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	repo, err := s.repos.Get(ctx, next.RepoID)
	if err != nil || repo.Archived() {
		return err
	}
	// A Claude usage limit does not hold pickup: a Claude runner claims nothing
	// while it holds (see JobsRepository.Claim), and an OpenCode runner runs the
	// queued job.
	approved := approvedTask(next)
	if err = checkRenderable(approved.Title, approved.Body); err != nil {
		return s.blockPickup(ctx, next.TaskID, err.Error())
	}
	access := repoAccess(ctx, s.github.Get(), repo)
	if reason := notCoveredReason(access, repo); reason != "" {
		return s.blockPickup(ctx, next.TaskID, reason)
	}
	_, err = s.jobs.queue.Create(ctx, models.Job{
		AlertKey: "", AlertContext: "", SlackChannel: "", SlackThreadTS: "",
		ID:              uuid.Nil,
		Kind:            "",
		TaskID:          next.TaskID,
		TaskNumber:      0,
		Routine:         "",
		RepoID:          repo.ID,
		Harness:         "",
		Model:           "",
		Prompt:          promptFor(approved),
		Status:          "",
		Branch:          s.branchOf(ctx, approved),
		SessionID:       "",
		Outcome:         "",
		ParentJobID:     nil,
		PRURL:           "",
		RunnerID:        nil,
		PRState:         "",
		PRCI:            "",
		PRReview:        "",
		CreatedBy:       autoPickupAuthor,
		CreatedAt:       time.Time{},
		StartedAt:       nil,
		Limited:         false,
		LimitResetsAt:   nil,
		FinishedHarness: "",
		FinishedModel:   "",
		LastCheckIn:     nil,
		FinishedAt:      nil,
	})
	if err != nil {
		return err
	}
	_, err = moveStage(ctx, s.tasks.stages, next.TaskID, models.StatusInProgress)
	return err
}

// blockPickup comments why a Ready task was passed over and records it so
// NextReady skips the task until its next Ready move.
func (s *JobService) blockPickup(
	ctx context.Context,
	taskID uuid.UUID,
	reason string,
) error {
	body := "Not picked up automatically: " + reason
	if _, err := s.tasks.edit.AddComment(ctx, taskID, systemAuthor, body); err != nil {
		return err
	}
	_, err := s.tasks.pickup.BlockPickup(ctx, taskID, reason)
	return err
}

// approvedTask is the task as a human approved it at the Ready move: only the text
// a prompt and a branch name are built from.
func approvedTask(c *models.PickupCandidate) *models.Task {
	return &models.Task{
		ID: c.TaskID, Number: c.Number, RepoID: c.RepoID, Title: c.Title,
		Body: c.Body, Status: "",
		Priority: "", Labels: nil, CreatedBy: "", CreatedAt: time.Time{},
		UpdatedAt: time.Time{}, CommentCount: 0, PRURL: "", PRState: "", PRCI: "",
		PRReview: "", PRMergeable: "",
		PickupBlocked: "", MergeSHA: "", Deploy: "",
		DeployReason: "",
		Wait:         nil,
		Signals:      nil,
	}
}

// PickupPaused reports whether auto pickup is paused for the whole board.
func (s *JobService) PickupPaused(ctx context.Context) (bool, error) {
	return s.settings.PickupPaused(ctx)
}

// SetPickupPaused pauses or resumes auto pickup. Pausing is the emergency stop, so
// anyone who can reach the board may. Resuming lets agents start work unattended
// again, so like the Ready move it takes a human admin in a browser.
func (s *JobService) SetPickupPaused(
	ctx context.Context,
	actor models.Actor,
	paused bool,
) error {
	if !paused && !actor.IsBrowserAdmin() {
		return forbidden("only a human admin in a browser session can resume pickup")
	}
	return s.settings.SetPickupPaused(ctx, paused)
}

// QueuedCount is how many jobs wait for a runner, which a runner's watchdog
// compares with its own claims.
func (s *JobService) QueuedCount(ctx context.Context) (int, error) {
	return s.jobs.state.CountQueued(ctx)
}

// OfflineAfter is how long a job may wait with no runner online before Slack hears
// of it.
const OfflineAfter = 10 * time.Minute

// CheckRunnerOffline tells Slack once when the oldest queued job has waited longer
// than OfflineAfter and no runner is online. A runner that is online but busy
// with another job is not offline.
func (s *JobService) CheckRunnerOffline(ctx context.Context) error {
	job, err := s.jobs.state.OldestQueued(ctx)
	if errors.Is(err, storage.ErrNotFound) {
		s.setAlerted(uuid.Nil)
		return nil
	}
	if err != nil {
		return err
	}
	now := s.now()
	waited := now.Sub(job.CreatedAt)
	if waited < OfflineAfter {
		return nil
	}
	runners, err := s.runners.List(ctx)
	if err != nil {
		return err
	}
	for i := range runners {
		if runners[i].Online(now) {
			return s.checkStalled(ctx)
		}
	}
	if !s.setAlerted(job.ID) {
		return nil
	}
	waiting := "routine " + job.Routine
	if !job.IsRoutine() {
		waiting = s.taskLink(ctx, job.TaskID)
	}
	s.say.say(ctx, fmt.Sprintf(
		":zzz: No runner is online, and %s has waited %d minutes for one.",
		waiting, int(waited.Minutes())))
	return nil
}

// StallAfter is how long a job may be queued with nothing running before the board
// shows a banner and Slack hears of it.
const StallAfter = 15 * time.Minute

// Stalled reports whether the oldest queued job has waited StallAfter while no job
// runs. A Claude usage limit has its own notice, so it is not a stall.
func (s *JobService) Stalled(ctx context.Context) (bool, error) {
	job, err := s.stalledJob(ctx)
	return job != nil, err
}

func (s *JobService) stalledJob(ctx context.Context) (*models.Job, error) {
	job, err := s.jobs.state.OldestQueued(ctx)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, nil //nolint:nilnil // no stall is an answer, not an error
	}
	if err != nil {
		return nil, err
	}
	if s.now().Sub(job.CreatedAt) < StallAfter {
		return nil, nil //nolint:nilnil // still within the grace period
	}
	running, err := s.jobs.state.AnyRunning(ctx)
	if err != nil || running {
		return nil, err
	}
	until, err := s.jobs.state.ActiveLimit(ctx)
	if err != nil || until != nil {
		return nil, err
	}
	return job, nil
}

// checkStalled tells Slack once per waiting job that an online runner is running
// nothing.
func (s *JobService) checkStalled(ctx context.Context) error {
	job, err := s.stalledJob(ctx)
	if err != nil {
		return err
	}
	s.offlineMu.Lock()
	defer s.offlineMu.Unlock()
	if job == nil {
		s.alertedStalled = uuid.Nil
		return nil
	}
	if s.alertedStalled == job.ID {
		return nil
	}
	s.alertedStalled = job.ID
	waiting := "routine " + job.Routine
	if !job.IsRoutine() {
		waiting = s.taskLink(ctx, job.TaskID)
	}
	s.say.say(ctx, fmt.Sprintf(
		":warning: A runner is online but nothing is running, and %s has waited %d minutes.",
		waiting, int(s.now().Sub(job.CreatedAt).Minutes())))
	return nil
}

// setAlerted records the job the offline notice is for and reports whether that
// is a change, so the caller sends it once.
func (s *JobService) setAlerted(id uuid.UUID) bool {
	s.offlineMu.Lock()
	defer s.offlineMu.Unlock()
	changed := s.alertedOffline != id
	s.alertedOffline = id
	return changed
}

// SweepLost is ExpireLost for callers that can't act on a failure: reading the
// board must work even when the sweep doesn't, and the next read tries again.
func (s *JobService) SweepLost(ctx context.Context) {
	_ = s.ExpireLost(ctx)
}

// finishTask comments on the task and moves it to the column the job leaves it in.
func (s *JobService) finishTask(
	ctx context.Context,
	taskID uuid.UUID,
	author, body string,
	to models.Status,
) error {
	if _, err := s.tasks.edit.AddComment(ctx, taskID, author, body); err != nil {
		return err
	}
	_, err := moveStage(ctx, s.tasks.stages, taskID, to)
	return err
}

// ByTask lists a task's jobs, newest first.
func (s *JobService) ByTask(
	ctx context.Context,
	taskID uuid.UUID,
) ([]models.Job, error) {
	return s.jobs.read.ByTask(ctx, taskID)
}

// startQueuedTask moves the Ready task of a claimed job to In progress: a task
// counts as in progress only while a runner holds its job.
func (s *JobService) startQueuedTask(ctx context.Context, job *models.Job) error {
	if job.TaskID == uuid.Nil {
		return nil
	}
	task, err := s.tasks.read.Get(ctx, job.TaskID)
	if errors.Is(err, storage.ErrNotFound) {
		return nil
	}
	if err != nil || task.Status != models.StatusReady {
		return err
	}
	_, err = moveStage(ctx, s.tasks.stages, task.ID, models.StatusInProgress)
	return err
}

// TaskJobs maps each task to its running job, or to its place in the queue.
func (s *JobService) TaskJobs(
	ctx context.Context,
) (map[uuid.UUID]models.TaskJob, error) {
	active, err := s.jobs.read.Active(ctx)
	if err != nil || len(active) == 0 {
		return nil, err
	}
	runners, err := s.runners.List(ctx)
	if err != nil {
		return nil, err
	}
	names := make(map[uuid.UUID]string, len(runners))
	for _, r := range runners {
		names[r.ID] = r.Name
	}
	return models.TaskJobs(active, names), nil
}
