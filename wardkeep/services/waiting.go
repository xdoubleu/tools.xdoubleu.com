package services

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
)

// waitResumeAuthor creates the jobs that resume tasks whose wait is over.
const waitResumeAuthor = "system:waiting"

const waitResumePrompt = "The tasks you were waiting on are merged. Update your " +
	"branch from main, finish the work, and write the outcome."

// pickupPaused reports whether pickup is paused; resumed work is held back then.
func (s *JobService) pickupPaused(ctx context.Context) bool {
	paused, err := s.settings.PickupPaused(ctx)
	return err != nil || paused
}

// ResumeWaiting settles the tasks whose wait the board can see end. A
// wait the system recorded when a job found it depends on other tasks resumes
// that job's session on its branch, so the run that was approved goes on; a task
// with no session goes to Needs you, and one split into slices has nothing left to
// do once they merge: it goes to Done. Any other wait ends in place.
func (s *JobService) ResumeWaiting(ctx context.Context) (int, error) {
	return s.resumeWaitingColumn(ctx)
}

func (s *JobService) resumeWaiting(ctx context.Context, t *models.Task) error {
	jobs, err := s.jobs.read.ByTask(ctx, t.ID)
	if err != nil {
		return err
	}
	taskID := t.ID
	// Jobs are newest first: resume the newest session there is.
	i := slices.IndexFunc(jobs, func(j models.Job) bool { return j.SessionID != "" })
	if i < 0 {
		return s.finishTask(ctx, taskID, systemAuthor,
			"The tasks this one waited on are merged, but there is no session to "+
				"resume. Move it to Ready to start it again.",
			models.StatusNeedsYou)
	}
	last := jobs[i]
	if _, err = s.jobs.queue.Create(ctx, models.Job{
		AlertKey: "", AlertContext: "", SlackChannel: "", SlackThreadTS: "",
		ID: uuid.Nil, Kind: "", TaskID: taskID, TaskNumber: 0, RepoID: last.RepoID,
		Harness: "", Model: "", Prompt: waitResumePrompt,
		Status: "", Branch: last.Branch, SessionID: "", Outcome: "",
		ParentJobID: &last.ID, PRURL: "", RunnerID: nil, PRState: "", PRCI: "",
		PRReview: "", CreatedBy: waitResumeAuthor, CreatedAt: time.Time{},
		Routine: "", Limited: false, LimitResetsAt: nil,
		FinishedHarness: "", FinishedModel: "",
		StartedAt: nil, LastCheckIn: nil, FinishedAt: nil,
	}); err != nil {
		return err
	}
	// The move ends the wait, so a failure above leaves the task to retry.
	return s.finishTask(ctx, taskID, systemAuthor,
		"The tasks this one waited on are merged; it resumes on its branch once a "+
			"runner claims the job.",
		models.StatusReady)
}

// epicLabel prefixes the label a slice carries.
const epicLabel = "epic:"

// resolveSplit moves a waiting task to Done when everything it waited on is a slice
// filed after it (an epic: task), reporting whether it did.
func (s *JobService) resolveSplit(ctx context.Context, t *models.Task) (bool, error) {
	parts, err := s.tasks.read.ByKeys(ctx, nil, t.Wait.TaskNumbers)
	if err != nil {
		return false, err
	}
	if len(parts) == 0 {
		return false, nil
	}
	refs := make([]string, 0, len(parts))
	for i := range parts {
		sl := &parts[i]
		if !sl.CreatedAt.After(t.CreatedAt) || !isSlice(sl) {
			return false, nil
		}
		refs = append(refs, "T-"+strconv.FormatInt(sl.Number, 10))
	}
	return true, s.finishTask(ctx, t.ID, systemAuthor,
		"Split into "+strings.Join(refs, ", ")+", all done; nothing is left here.",
		models.StatusDone)
}

func isSlice(t *models.Task) bool {
	return slices.ContainsFunc(t.Labels, func(l string) bool {
		return strings.HasPrefix(strings.ToLower(l), epicLabel)
	})
}

// resumeWaitingColumn settles the tasks whose wait the board can see end: a tasks
// wait ends in place once every listed task merged, a deploy wait once each is
// live, and either sends its task to Backlog when a listed task was closed
// without shipping. An owner wait never ends. It returns how many settled.
func (s *JobService) resumeWaitingColumn(ctx context.Context) (int, error) {
	all, err := s.tasks.read.List(ctx, "")
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for i := range all {
		t := &all[i]
		if t.Wait == nil || len(t.Wait.TaskNumbers) == 0 ||
			t.Wait.Kind == models.WaitOwner {
			continue
		}
		moved, moveErr := s.settleWait(ctx, t)
		if moveErr != nil {
			errs = append(errs, fmt.Errorf("task T-%d: %w", t.Number, moveErr))
		}
		if moved {
			n++
		}
	}
	return n, errors.Join(errs...)
}

// settleDropped requeues or backlogs a waiting task whose awaited task was closed
// without shipping, reporting whether it moved.
func (s *JobService) settleDropped(
	ctx context.Context,
	t *models.Task,
	blockers []models.Task,
) (bool, error) {
	nums := t.Wait.TaskNumbers
	dropped := droppedBlockers(nums, blockers)
	if len(dropped) == 0 {
		return false, nil
	}
	if requeued, rqErr := s.requeueAlreadyFixed(ctx, t, nums, blockers); requeued ||
		rqErr != nil {
		return requeued, rqErr
	}
	return true, s.finishTask(ctx, t.ID, systemAuthor,
		"Dropped "+strings.Join(dropped, ", ")+" without shipping it, so this "+
			"task no longer waits on it. Moved to Backlog.", models.StatusBacklog)
}

func (s *JobService) settleWait(ctx context.Context, t *models.Task) (bool, error) {
	nums := t.Wait.TaskNumbers
	blockers, err := s.tasks.read.ByKeys(ctx, nil, nums)
	if err != nil {
		return false, err
	}
	if t.Wait.Kind == models.WaitTasks && allResolved(blockers, nums) {
		if done, splitErr := s.resolveSplit(ctx, t); done || splitErr != nil {
			return done, splitErr
		}
	}
	if handled, dropErr := s.settleDropped(ctx, t, blockers); handled || dropErr != nil {
		return handled, dropErr
	}
	if flagErr := s.flagStalledBlockers(ctx, t, blockers); flagErr != nil {
		return false, flagErr
	}
	if t.Wait.Kind == models.WaitDeploy {
		s.FillDeploy(ctx, blockers)
	}
	for i := range blockers {
		b := &blockers[i]
		shipped := b.Status == models.StatusDone || b.Status == models.StatusTesting ||
			b.MergeSHA != ""
		if !shipped || (t.Wait.Kind == models.WaitDeploy &&
			b.Deploy != models.DeployLive) {
			return false, nil
		}
	}
	switch t.Wait.SetBy {
	case waitResumeAuthor:
		// Paused pickup means no new jobs start, so the resume waits for it.
		if s.pickupPaused(ctx) {
			return false, nil
		}
		return true, s.resumeWaiting(ctx, t)
	case imageResumeAuthor:
		// A new job image resumes it, not the sandbox task merging.
		return false, nil
	}
	what := "merged"
	if t.Wait.Kind == models.WaitDeploy {
		what = "deployed"
	}
	return true, s.endWait(ctx, t.ID, "Everything this task waited on is "+what+
		": its wait is over.")
}

// endWait ends a task's wait where it stands: the task keeps its column.
func (s *JobService) endWait(ctx context.Context, taskID uuid.UUID, body string) error {
	if _, err := s.tasks.edit.AddComment(ctx, taskID, systemAuthor, body); err != nil {
		return err
	}
	return s.tasks.stages.ClearWait(ctx, taskID)
}

// allResolved reports whether every awaited task is Done, Testing or merged; a
// slice closed as superseded counts, though nothing merged for it.
func allResolved(blockers []models.Task, nums []int64) bool {
	if len(blockers) != len(nums) {
		return false
	}
	for i := range blockers {
		b := &blockers[i]
		if b.Status != models.StatusDone && b.Status != models.StatusTesting &&
			b.MergeSHA == "" {
			return false
		}
	}
	return true
}

// stalledMarker starts the comment that flags a wait nothing will end.
const stalledMarker = "Stalled: "

// flagStalledBlockers comments on a waiting task, once per blocker, when a task it
// waits on is in Backlog or Needs you: nothing runs those, so the wait never ends.
func (s *JobService) flagStalledBlockers(
	ctx context.Context,
	t *models.Task,
	blockers []models.Task,
) error {
	var comments []models.Comment
	loaded := false
	for i := range blockers {
		b := &blockers[i]
		if b.Status != models.StatusBacklog && b.Status != models.StatusNeedsYou {
			continue
		}
		if !loaded {
			var err error
			if comments, err = s.tasks.read.Comments(ctx, t.ID); err != nil {
				return err
			}
			loaded = true
		}
		body := stalledMarker + models.TaskRef(b.Number) + " is in " +
			string(b.Status) + ", where nothing runs it, so this task keeps waiting. " +
			"Move it to Ready."
		if slices.ContainsFunc(comments, func(c models.Comment) bool {
			return c.Author == systemAuthor && c.Body == body
		}) {
			continue
		}
		if _, err := s.tasks.edit.AddComment(ctx, t.ID, systemAuthor, body); err != nil {
			return err
		}
	}
	return nil
}

// droppedBlockers names the awaited tasks that are gone or Done with nothing
// merged.
func droppedBlockers(nums []int64, found []models.Task) []string {
	byNumber := make(map[int64]*models.Task, len(found))
	for i := range found {
		byNumber[found[i].Number] = &found[i]
	}
	var out []string
	for _, n := range nums {
		b, ok := byNumber[n]
		if !ok || (b.Status == models.StatusDone && b.MergeSHA == "" &&
			b.PRState != StateMerged) {
			out = append(out, "T-"+strconv.FormatInt(n, 10))
		}
	}
	return out
}

// requeuedMarker starts the comment that records a requeue, so a second identical
// block is told apart from the first.
const requeuedMarker = "Requeued: "

// requeueAlreadyFixed moves the waiting task to Ready when every dropped blocker
// closed on an Already-fixed outcome, so a retry can succeed. It does so once per
// blocker finding; a repeat falls through to the Backlog move.
func (s *JobService) requeueAlreadyFixed(
	ctx context.Context,
	t *models.Task,
	nums []int64,
	found []models.Task,
) (bool, error) {
	dropped := droppedNumbers(nums, found)
	var notes []string
	for i := range found {
		b := &found[i]
		if !slices.Contains(dropped, b.Number) {
			continue
		}
		jobs, err := s.jobs.read.ByTask(ctx, b.ID)
		if err != nil {
			return false, err
		}
		finding := ""
		for j := range jobs { // newest first
			if jobs[j].Status == models.JobSucceeded {
				finding = alreadyFixedFinding(jobs[j].Outcome)
				break
			}
		}
		if finding == "" {
			return false, nil
		}
		notes = append(notes, models.TaskRef(b.Number)+" found: "+finding)
	}
	if len(notes) == 0 || len(notes) != len(dropped) {
		return false, nil
	}
	body := requeuedMarker + strings.Join(notes, "; ") +
		". Its work was already done, so this task is retried once."
	comments, err := s.tasks.read.Comments(ctx, t.ID)
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(comments, func(c models.Comment) bool {
		return c.Author == systemAuthor && c.Body == body
	}) {
		return false, nil
	}
	return true, s.finishTask(ctx, t.ID, systemAuthor, body, models.StatusReady)
}

// alreadyFixedFinding returns the text of the outcome's Already-fixed: line, or ""
// when it has none.
func alreadyFixedFinding(outcome string) string {
	for l := range strings.SplitSeq(outcome, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(l), "Already-fixed:"); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

// droppedNumbers is droppedBlockers as task numbers.
func droppedNumbers(nums []int64, found []models.Task) []int64 {
	var out []int64
	for _, ref := range droppedBlockers(nums, found) {
		n, err := strconv.ParseInt(strings.TrimPrefix(ref, "T-"), 10, 64)
		if err == nil {
			out = append(out, n)
		}
	}
	return out
}
