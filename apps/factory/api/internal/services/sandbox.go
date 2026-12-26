package services

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
)

// shortJobIDLen is how much of a job id a person needs to tell jobs apart.
const shortJobIDLen = 8

// SandboxLabel marks a task about a problem with the job sandbox.
const SandboxLabel = "factory-sandbox"

// IsSandboxTask reports whether t carries the sandbox label.
func IsSandboxTask(t *domain.Task) bool {
	return slices.ContainsFunc(t.Labels, func(l string) bool {
		return strings.EqualFold(l, SandboxLabel)
	})
}

// ReportSandbox files a sandbox problem: it comments on the open task the title
// names (T-n), else the repo's open sandbox task with the same or a close title,
// else creates one in Ready at P1, so it is claimed ahead of other work. created
// is false for a repeat.
func (s *TaskService) ReportSandbox(
	ctx context.Context,
	actor domain.Actor,
	repoID uuid.UUID,
	title, body string,
) (*domain.Task, bool, error) {
	in, err := normalise(TaskInput{
		Title: title, Body: body, Priority: domain.PriorityP1,
		Labels: []string{SandboxLabel, bugLabel}, Status: "",
	})
	if err != nil {
		return nil, false, err
	}
	all, err := s.repo.List(ctx, "")
	if err != nil {
		return nil, false, err
	}
	if t := findCovering(all, repoID, in.Title); t != nil {
		comment, cerr := normaliseComment(cmp.Or(in.Body, "Seen again."))
		if cerr != nil {
			return nil, false, cerr
		}
		_, err = s.repo.AddComment(ctx, t.ID, actor.String(), comment)
		return t, false, err
	}
	task, err := s.Create(ctx, actor, repoID, in)
	return task, err == nil, err
}

const maxBlockedTitle = 100

// waitingPattern matches wording for work that does not exist yet, which is a
// dependency on other tasks, not a sandbox gap.
var waitingPattern = regexp.MustCompile(
	`(?i)\b(doesn't|does not|don't|do not|not) exist yet\b`)

// isSandboxGap reports whether a Blocked line can be a sandbox gap: one naming
// tasks or work that does not exist yet is a dependency.
func isSandboxGap(blocked string) bool {
	if strings.HasPrefix(blocked, "The agent exited with status") ||
		strings.HasPrefix(blocked, "The sandbox could not run the job") {
		return false
	}
	return !taskRefPattern.MatchString(blocked) && !waitingPattern.MatchString(blocked)
}

// waitingRefs normalises refs to distinct "T-n" references, keeping their order.
func waitingRefs(refs []string) []string {
	var out []string
	for _, r := range refs {
		for _, m := range taskRefPattern.FindAllString(r, -1) {
			if !slices.Contains(out, m) {
				out = append(out, m)
			}
		}
	}
	return out
}

// ReportBlocked handles what stopped a job, found by the runner. A task waiting on
// other tasks (waitingOn, or a Blocked line naming them) goes to Backlog with a
// comment and nothing is filed; a sandbox gap becomes a sandbox task in the job's
// repo (grouped like ReportSandbox). Only the runner that ran the job may report
// for it.
func (s *JobService) ReportBlocked(
	ctx context.Context,
	runnerID, jobID uuid.UUID,
	blocked string,
	waitingOn []string,
) error {
	blocked = strings.TrimSpace(blocked)
	waiting := waitingRefs(waitingOn)
	if len(waiting) == 0 && !isSandboxGap(blocked) {
		waiting = waitingRefs([]string{blocked})
	}
	if blocked == "" && len(waiting) == 0 {
		return nil
	}
	job, err := s.jobs.Get(ctx, jobID)
	if err != nil {
		return err
	}
	if job.RunnerID == nil || *job.RunnerID != runnerID {
		return conflict("the job belongs to another runner")
	}
	// A task never waits on itself: that would park it with nothing to wake it.
	self := "T-" + strconv.FormatInt(job.TaskNumber, 10)
	waiting = slices.DeleteFunc(waiting, func(r string) bool { return r == self })
	if len(waiting) > 0 {
		return s.backlogWaiting(ctx, job, waiting)
	}
	if !isSandboxGap(blocked) {
		return nil
	}
	s.reportSetup(ctx, job, blocked)
	first, _, _ := strings.Cut(blocked, "\n")
	title := "Sandbox: " + strings.TrimSpace(first)
	who := "T-" + strconv.FormatInt(job.TaskNumber, 10)
	if job.IsRoutine() {
		// One task per routine, not one per run: the text of a run varies.
		title = "Sandbox: routine " + job.Routine + " is blocked"
		who = "routine " + job.Routine
	}
	if r := []rune(title); len(r) > maxBlockedTitle {
		title = string(r[:maxBlockedTitle])
	}
	body := "Reported by the runner for " + who + " (job " +
		job.ID.String()[:shortJobIDLen] + "):\n\n" + blocked
	actor := domain.Actor{
		Kind: domain.ActorAgent, ID: "runner:" + runnerID.String(),
		Browser: false, Admin: false, Via: "",
	}
	tasks := &TaskService{repo: s.tasks, repos: nil}
	if noImageFix(blocked) {
		// No new image can unblock it: a bug to fix, not a task to park on.
		_, _, err = tasks.reportBug(ctx, actor, job.RepoID,
			strings.TrimPrefix(title, "Sandbox: "), body)
		return err
	}
	sandbox, _, err := tasks.ReportSandbox(ctx, actor, job.RepoID, title, body)
	if err == nil && !job.IsRoutine() && sandbox.ID != job.TaskID {
		if flakeGapPattern.MatchString(blocked) {
			// A new job image can't help; the repo's flake fix merging does.
			return s.backlogWaiting(ctx, job,
				[]string{"T-" + strconv.FormatInt(sandbox.Number, 10)})
		}
		err = s.park(ctx, job, sandbox)
	}
	return err
}

// flakeGapPattern matches a Blocked line about a repo's flake.nix: a tool gap
// the repo's own flake fixes, not the job image.
var flakeGapPattern = regexp.MustCompile(`(?i)\bflake(\.nix|\.lock)?\b`)

// noImagePattern matches an agent saying that no change to the job image fixes
// its gap.
var noImagePattern = regexp.MustCompile(
	`(?i)\bno (containerfile|image|dockerfile) (fix|change)\b|` +
		`\b(image|containerfile) (change|fix) (can't|cannot|won't|would not|will not)\b`)

// noImageFix reports whether a Blocked line says no image change can fix its gap.
func noImageFix(blocked string) bool {
	return noImagePattern.MatchString(blocked)
}

// reportBug files a plain bug task (straight into Ready) unless an open task in
// the repo already has the title. created is false for a repeat.
func (s *TaskService) reportBug(
	ctx context.Context,
	actor domain.Actor,
	repoID uuid.UUID,
	title, body string,
) (*domain.Task, bool, error) {
	in, err := normalise(TaskInput{
		Title: title, Body: body, Priority: domain.PriorityP2,
		Labels: []string{"bug"}, Status: "",
	})
	if err != nil {
		return nil, false, err
	}
	all, err := s.repo.List(ctx, "")
	if err != nil {
		return nil, false, err
	}
	for i := range all {
		t := &all[i]
		if t.RepoID == repoID && t.Status != domain.StatusDone &&
			strings.EqualFold(t.Title, in.Title) {
			return t, false, nil
		}
	}
	task, err := s.Create(ctx, actor, repoID, in)
	return task, err == nil, err
}

// backlogWaiting moves a task whose job found it depends on other tasks to
// Waiting, with a tasks wait on them, so ResumeWaiting resumes it once they merge.
// A task with a pull request stays where it is; one whose dependencies had all
// merged already goes to Needs you.
func (s *JobService) backlogWaiting(
	ctx context.Context,
	job *domain.Job,
	waiting []string,
) error {
	if job.PRURL != "" {
		return nil
	}
	numbers := refNumbers(waiting)
	merged, err := s.tasks.AllMerged(ctx, numbers)
	if err != nil {
		return err
	}
	if merged {
		// Its wait would be over at once and resume the same run again.
		return s.finishTask(ctx, job.TaskID, systemAuthor,
			"The job waits on "+strings.Join(waiting, ", ")+
				", but they were already merged, so something else blocks it. "+
				"The job's outcome:\n\n"+job.Outcome,
			domain.StatusNeedsYou)
	}
	return s.waitOnTasks(ctx, job.TaskID, waitResumeAuthor, numbers,
		"Waiting on "+strings.Join(waiting, ", ")+
			"; it resumes by itself once they are merged.")
}

// waitOnTasks parks a task in Ready with a tasks wait on the numbered tasks,
// recorded as set by the system author; pickup skips a task with a wait.
func (s *JobService) waitOnTasks(
	ctx context.Context,
	taskID uuid.UUID,
	author string,
	numbers []int64,
	text string,
) error {
	if err := s.finishTask(ctx, taskID, systemAuthor, text,
		domain.StatusReady); err != nil {
		return err
	}
	kind, id, _ := strings.Cut(author, ":")
	return s.tasks.SetWait(ctx, taskID, domain.WaitParams{
		Kind: domain.WaitTasks, TaskNumbers: numbers, Text: text, ReviewAt: nil,
		PRURL: "", Branch: "", HeadSHA: "", ResumeCount: 0, ParkedAt: nil,
	}, domain.Actor{
		Kind: domain.ActorKind(kind), ID: id, Browser: false, Admin: false, Via: "",
	})
}

// refNumbers is the task numbers of "T-n" refs.
func refNumbers(refs []string) []int64 {
	out := make([]int64, 0, len(refs))
	for _, r := range refs {
		if n, err := strconv.ParseInt(strings.TrimPrefix(r, "T-"), 10, 64); err == nil {
			out = append(out, n)
		}
	}
	return out
}
