package services

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/apps/factory/api/internal/joblog"
	"tools.xdoubleu.com/apps/factory/api/internal/routines"
	"tools.xdoubleu.com/kit/api/database"
)

// StatusNames lists the board columns as the agent tools name them.
const StatusNames = "backlog, waiting, ready, in_progress, in_review, needs_you, " +
	"testing or done"

// MaxBulkMove bounds one MoveTasks call.
const MaxBulkMove = 200

// shortJobID is how many characters of a job id name it in a notice.
const shortJobID = 8

// BoardService is what a person in the browser and an agent over MCP both do to
// tasks and routines: one rule set, whoever the caller is.
// logTail is the end of a job's log.
type logTail interface {
	Tail(
		ctx context.Context,
		jobID uuid.UUID,
		n int,
	) (*domain.Job, []domain.JobEvent, error)
}

// accountScopes is what a job's agent account may act on.
type accountScopes interface {
	TaskScope(ctx context.Context, userID uuid.UUID) (*uuid.UUID, error)
	JobOf(ctx context.Context, userID uuid.UUID) (*domain.Job, error)
}

type BoardService struct {
	tasks    *TaskService
	jobs     *JobService
	log      logTail
	accounts accountScopes
	routines *routines.Routines
}

// Board is the task list with the hints the board shows beside it.
type Board struct {
	Tasks        []domain.Task
	PickupPaused bool
	// LimitedUntil is nil when the model is not rate limited.
	LimitedUntil *time.Time
	QueueStalled bool
	// LingeringGate lists the lingering pull requests holding auto pickup.
	LingeringGate []domain.LingeringGate
	// TaskJobs is the running or queued job of each task that has one.
	TaskJobs map[uuid.UUID]domain.TaskJob
}

// TaskDetail is a task with everything shown beside it.
type TaskDetail struct {
	Task     *domain.Task
	Comments []domain.Comment
	Jobs     []domain.Job
	Pulls    []domain.LinkedPullRequest
}

// TaskPatch is a partial edit: a nil field is left as it is. Labels replaces them
// all; the removals (ignoring case) and then the additions apply on top.
type TaskPatch struct {
	Title        *string
	Body         *string
	Priority     *domain.Priority
	Labels       *[]string
	AddLabels    []string
	RemoveLabels []string
}

// BulkFailure is a task a bulk move could not move, and why.
type BulkFailure struct {
	ID    string
	Error string
}

// BulkMove is the outcome of moving many tasks.
type BulkMove struct {
	Moved  []string
	Failed []BulkFailure
}

// scope is the task a job's own account is confined to. A routine job's account
// is scoped but has no task: it reads, files and comments board-wide, and may
// move a card into Testing or Done, never Ready.
type scope struct {
	scoped bool
	task   uuid.UUID
}

func unscoped() scope {
	return scope{scoped: false, task: uuid.Nil}
}

func (c scope) confined() bool {
	return c.scoped && c.task != uuid.Nil
}

// scopeOf is the limit on the actor's account. Only an agent's account can have
// one.
func (b *BoardService) scopeOf(ctx context.Context, actor domain.Actor) (scope, error) {
	if actor.Kind != domain.ActorAgent {
		return unscoped(), nil
	}
	userID, err := uuid.Parse(actor.ID)
	if err != nil {
		return unscoped(), forbidden("this tool is for agent accounts only")
	}
	id, err := b.accounts.TaskScope(ctx, userID)
	if err != nil || id == nil {
		return unscoped(), err
	}
	return scope{scoped: true, task: *id}, nil
}

// refuseJob stops a job's own account from doing what only a board-wide account
// may.
func (b *BoardService) refuseJob(
	ctx context.Context,
	actor domain.Actor,
	what string,
) error {
	sc, err := b.scopeOf(ctx, actor)
	if err != nil {
		return err
	}
	if sc.scoped {
		return forbidden("a job can't " + what)
	}
	return nil
}

// onlyOwnTask hides a task other than the account's own, if it has a scope: a
// job's account hears the same as for one that doesn't exist. Sandbox and retro
// tasks stay visible (see jobCanSee).
func (b *BoardService) onlyOwnTask(
	ctx context.Context,
	actor domain.Actor,
	id uuid.UUID,
) error {
	sc, err := b.scopeOf(ctx, actor)
	if err != nil {
		return err
	}
	if sc.confined() && id != sc.task {
		task, _, getErr := b.tasks.Get(ctx, id)
		if getErr != nil || !jobCanSee(task) {
			return database.ErrResourceNotFound
		}
	}
	return nil
}

// ListTasks lists the tasks the filter keeps and the actor may see, without their
// bodies. The board is polled while a runner may be gone, so this is where a job
// that stopped checking in gets noticed and its task parked in Needs you.
func (b *BoardService) ListTasks(
	ctx context.Context,
	actor domain.Actor,
	f domain.TaskFilter,
) (*Board, error) {
	if f.Status != "" && !f.Status.Valid() {
		return nil, badRequest("status must be one of " + StatusNames)
	}
	sc, err := b.scopeOf(ctx, actor)
	if err != nil {
		return nil, err
	}
	b.jobs.SweepLost(ctx)
	tasks, err := b.tasks.Find(ctx, f)
	if err != nil {
		return nil, err
	}
	if sc.confined() {
		tasks = slices.DeleteFunc(tasks, func(t domain.Task) bool {
			return t.ID != sc.task && !jobCanSee(&t)
		})
	}
	b.jobs.FillDeploy(ctx, tasks)
	paused, err := b.jobs.PickupPaused(ctx)
	if err != nil {
		return nil, err
	}
	// The hints below are optional: if one cannot be read, the board still loads.
	until, _ := b.jobs.ActiveLimit(ctx)
	stalled, _ := b.jobs.Stalled(ctx)
	gate, _ := b.jobs.LingeringGate(ctx)
	taskJobs, _ := b.jobs.TaskJobs(ctx)
	return &Board{
		Tasks: tasks, PickupPaused: paused, LimitedUntil: until, QueueStalled: stalled,
		LingeringGate: gate, TaskJobs: taskJobs,
	}, nil
}

// GetTask returns one task by reference with its comments, jobs and pull requests.
func (b *BoardService) GetTask(
	ctx context.Context,
	actor domain.Actor,
	ref string,
) (*TaskDetail, error) {
	id, err := b.tasks.Resolve(ctx, ref)
	if err != nil {
		return nil, err
	}
	if err = b.onlyOwnTask(ctx, actor, id); err != nil {
		return nil, err
	}
	// The sheet polls this while a job runs, so a dead runner's job must be
	// marked lost here too.
	b.jobs.SweepLost(ctx)
	task, comments, err := b.tasks.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	filled := []domain.Task{*task}
	b.jobs.FillDeploy(ctx, filled)
	jobs, err := b.jobs.ByTask(ctx, id)
	if err != nil {
		return nil, err
	}
	pulls, err := b.jobs.PullRequestsOf(ctx, id)
	if err != nil {
		return nil, err
	}
	return &TaskDetail{Task: &filled[0], Comments: comments, Jobs: jobs, Pulls: pulls}, nil
}

// GetJob returns a job with its last events; a job's own account reads only its
// own task's jobs, as for the task itself.
func (b *BoardService) GetJob(
	ctx context.Context,
	actor domain.Actor,
	id uuid.UUID,
	tail int,
) (*domain.Job, []domain.JobEvent, error) {
	if tail <= 0 {
		tail = joblog.DefaultTail
	}
	job, events, err := b.log.Tail(ctx, id, tail)
	if err != nil {
		return nil, nil, err
	}
	if err = b.onlyOwnTask(ctx, actor, job.TaskID); err != nil {
		return nil, nil, err
	}
	return job, events, nil
}

// CreateTask files a task. A job's account may only report a sandbox problem: the
// label, priority and column are fixed, and a repeat comments on the open task.
func (b *BoardService) CreateTask(
	ctx context.Context,
	actor domain.Actor,
	repoID uuid.UUID,
	in TaskInput,
) (*domain.Task, error) {
	sc, err := b.scopeOf(ctx, actor)
	if err != nil {
		return nil, err
	}
	if sc.confined() && isSandboxReport(in) {
		task, _, repErr := b.tasks.ReportSandbox(ctx, actor, repoID, in.Title, in.Body)
		return task, repErr
	}
	if sc.confined() {
		in.Status = jobStartStatus(in)
	}
	if in.Labels, err = b.tagRoutineFound(ctx, actor, in); err != nil {
		return nil, err
	}
	return b.tasks.Create(ctx, actor, repoID, in)
}

// retroLabel marks what a job's closing retro found slowing it down.
const retroLabel = "factory-retro"

// jobCanSee reports whether a task other than a job's own stays visible to it:
// sandbox tasks, where it reports a gap, and retro findings, which it must find
// to comment on instead of filing the same cause again.
func jobCanSee(t *domain.Task) bool {
	return IsSandboxTask(t) || domain.HasLabel(t.Labels, retroLabel)
}

// jobStartStatus is the column a task filed by a job starts in. A job files what
// it asks for but can't approve work, so Backlog; a finding (bug, retro finding,
// routine find) is the exception, left to start in Ready like any other agent's.
func jobStartStatus(in TaskInput) domain.Status {
	if isFinding(in.Labels) {
		return ""
	}
	return domain.StatusBacklog
}

// isSandboxReport tells a job's sandbox-gap report (titled "Sandbox: ...", or
// labelled factory-sandbox) from any other task it files.
func isSandboxReport(in TaskInput) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(in.Title)), "sandbox:") ||
		domain.HasLabel(in.Labels, SandboxLabel)
}

// foundByRoutine matches the line a session writes when it files a finding on a
// routine's behalf.
var foundByRoutine = regexp.MustCompile("(?i)found by the `?[a-z0-9-]+`? routine")

// tagRoutineFound adds routine-found to the labels of an agent's task when the
// agent runs a routine's job, or the body says a routine found it, so it starts
// in Ready and skips Testing after its fix merges whatever the agent passed in.
func (b *BoardService) tagRoutineFound(
	ctx context.Context,
	actor domain.Actor,
	in TaskInput,
) ([]string, error) {
	if actor.Kind != domain.ActorAgent || domain.HasLabel(in.Labels, routineFoundLabel) {
		return in.Labels, nil
	}
	found := foundByRoutine.MatchString(in.Body)
	if !found {
		userID, err := uuid.Parse(actor.ID)
		if err != nil {
			return in.Labels, nil //nolint:nilerr // not a job's account; Create judges it
		}
		job, err := b.accounts.JobOf(ctx, userID)
		if err != nil {
			return nil, err
		}
		found = job != nil && job.IsRoutine()
	}
	if !found {
		return in.Labels, nil
	}
	return append(slices.Clone(in.Labels), routineFoundLabel), nil
}

// AddComment comments on the task a reference names.
func (b *BoardService) AddComment(
	ctx context.Context,
	actor domain.Actor,
	ref, body string,
) (*domain.Comment, error) {
	id, err := b.tasks.Resolve(ctx, ref)
	if err != nil {
		return nil, err
	}
	if err = b.onlyOwnTask(ctx, actor, id); err != nil {
		return nil, err
	}
	return b.tasks.Comment(ctx, actor, id, body)
}

// WaitInput is the wait of a move into Waiting as a caller names it.
type WaitInput struct {
	Kind     domain.WaitKind
	TaskRefs []string
	Text     string
	// ReviewAt is RFC3339, or empty.
	ReviewAt string
}

// MoveTask moves the task a reference names to a column; a move into Waiting
// carries its wait. A task job's account can't: the factory moves its task when
// the job ends. A routine's account may move a card into Testing or Done, never
// Ready.
func (b *BoardService) MoveTask(
	ctx context.Context,
	actor domain.Actor,
	ref string,
	status domain.Status,
	wait *WaitInput,
) (*domain.Task, error) {
	id, err := b.tasks.Resolve(ctx, ref)
	if err != nil {
		return nil, err
	}
	if err = b.checkJobMove(ctx, actor, status); err != nil {
		return nil, err
	}
	params, err := b.waitParams(ctx, wait)
	if err != nil {
		return nil, err
	}
	task, err := b.tasks.MoveWaiting(ctx, actor, id, status, params)
	if err != nil {
		return nil, err
	}
	b.settleDone(ctx, id, status)
	return task, nil
}

// settleDone cancels the task's queued or running job when the task is moved to
// Done, so a stale job cannot run finished work again. Best effort: the task is
// Done either way, and a missed cancel is what the reconciler repairs.
func (b *BoardService) settleDone(
	ctx context.Context,
	id uuid.UUID,
	status domain.Status,
) {
	if status != domain.StatusDone {
		return
	}
	_ = b.jobs.CancelForTask(ctx, id)
}

// waitParams resolves a wait's task references; nil stays nil.
func (b *BoardService) waitParams(
	ctx context.Context,
	in *WaitInput,
) (*domain.WaitParams, error) {
	if in == nil {
		return nil, nil //nolint:nilnil // no wait
	}
	out := &domain.WaitParams{
		Kind: in.Kind, TaskNumbers: nil, Text: strings.TrimSpace(in.Text), ReviewAt: nil,
		PRURL: "", Branch: "", HeadSHA: "", ResumeCount: 0, ParkedAt: nil,
	}
	if in.ReviewAt != "" {
		at, err := time.Parse(time.RFC3339, in.ReviewAt)
		if err != nil {
			return nil, badRequest("review_at must be RFC3339")
		}
		out.ReviewAt = &at
	}
	for _, ref := range in.TaskRefs {
		id, err := b.tasks.Resolve(ctx, ref)
		if err != nil {
			return nil, err
		}
		t, _, err := b.tasks.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		out.TaskNumbers = append(out.TaskNumbers, t.Number)
	}
	return out, nil
}

// routineMove is where a routine's own account may move a card: merged work
// into Testing, superseded work into Done. Ready stays the approval only a
// person or a person-made agent gives.
func routineMove(status domain.Status) bool {
	return status == domain.StatusTesting || status == domain.StatusDone
}

// checkJobMove stops a job's own account from moving what it may not: a task job
// never moves its task (the factory does when the job ends), and a routine's
// account may only move a card into Testing or Done.
func (b *BoardService) checkJobMove(
	ctx context.Context,
	actor domain.Actor,
	status domain.Status,
) error {
	sc, err := b.scopeOf(ctx, actor)
	if err != nil {
		return err
	}
	if !sc.scoped {
		return nil
	}
	if sc.confined() {
		return forbidden(
			"a job can't move tasks: the factory moves its task when the job ends")
	}
	if !routineMove(status) {
		return forbidden("a routine can only move a card to testing or done")
	}
	return nil
}

// MoveTasks moves many tasks to one column and reports which could not move.
func (b *BoardService) MoveTasks(
	ctx context.Context,
	actor domain.Actor,
	refs []string,
	status domain.Status,
) (*BulkMove, error) {
	refs, err := checkBulk(refs, status)
	if err != nil {
		return nil, err
	}
	if err = b.checkJobMove(ctx, actor, status); err != nil {
		return nil, err
	}
	out := &BulkMove{Moved: make([]string, 0, len(refs)), Failed: []BulkFailure{}}
	for _, ref := range refs {
		id, moveErr := b.tasks.Resolve(ctx, ref)
		if moveErr == nil {
			_, moveErr = b.tasks.Move(ctx, actor, id, status)
		}
		if moveErr != nil {
			out.Failed = append(out.Failed, BulkFailure{ID: ref, Error: moveErr.Error()})
			continue
		}
		b.settleDone(ctx, id, status)
		out.Moved = append(out.Moved, ref)
	}
	return out, nil
}

// checkBulk validates a bulk move and returns its references sorted and deduped.
func checkBulk(refs []string, status domain.Status) ([]string, error) {
	if len(refs) == 0 || len(refs) > MaxBulkMove {
		return nil, badRequest("ids must hold between 1 and 200 task ids")
	}
	if !status.Valid() {
		return nil, badRequest("status must be one of " + StatusNames)
	}
	return slices.Compact(slices.Sorted(slices.Values(refs))), nil
}

// UpdateTask applies a patch to the task a reference names. A job's account
// can't edit. Any other actor may edit a task in any column: a Ready task's
// approved text is snapshotted at the Ready move, so a running job is unaffected.
func (b *BoardService) UpdateTask(
	ctx context.Context,
	actor domain.Actor,
	ref string,
	patch TaskPatch,
) (*domain.Task, error) {
	if err := b.refuseJob(ctx, actor, "edit tasks"); err != nil {
		return nil, err
	}
	id, err := b.tasks.Resolve(ctx, ref)
	if err != nil {
		return nil, err
	}
	current, _, err := b.tasks.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	in := applyPatch(current, patch)
	return b.tasks.Update(ctx, actor, id, in)
}

// applyPatch is the edit the patch makes to the current task.
func applyPatch(current *domain.Task, patch TaskPatch) TaskInput {
	in := TaskInput{
		Title: current.Title, Body: current.Body, Priority: current.Priority,
		Labels: current.Labels, Status: "",
	}
	if patch.Title != nil {
		in.Title = *patch.Title
	}
	if patch.Body != nil {
		in.Body = *patch.Body
	}
	if patch.Priority != nil {
		in.Priority = *patch.Priority
	}
	if patch.Labels != nil {
		in.Labels = *patch.Labels
	}
	in.Labels = mergeLabels(in.Labels, patch.AddLabels, patch.RemoveLabels)
	return in
}

// mergeLabels applies the removals (ignoring case) and then the additions,
// keeping order and dropping duplicates.
func mergeLabels(current, add, remove []string) []string {
	out := []string{}
	for _, l := range current {
		if !containsFold(remove, l) {
			out = append(out, l)
		}
	}
	for _, l := range add {
		if !containsFold(out, l) {
			out = append(out, l)
		}
	}
	return out
}

func containsFold(list []string, label string) bool {
	return slices.ContainsFunc(list, func(l string) bool {
		return strings.EqualFold(l, label)
	})
}

// ListRoutines lists every routine with its newest job.
func (b *BoardService) ListRoutines(ctx context.Context) ([]domain.Routine, error) {
	return b.routines.List(ctx)
}

// SaveRoutine creates or changes a routine.
func (b *BoardService) SaveRoutine(
	ctx context.Context,
	actor domain.Actor,
	in routines.Input,
) (*domain.Routine, error) {
	actor, err := b.routineActor(ctx, actor, in.RepoID, in.Name)
	if err != nil {
		return nil, err
	}
	return b.routines.Save(ctx, actor, in)
}

// DeleteRoutine deletes a routine and cancels its queued or running job.
func (b *BoardService) DeleteRoutine(
	ctx context.Context,
	actor domain.Actor,
	repoID uuid.UUID,
	name string,
) error {
	actor, err := b.routineActor(ctx, actor, repoID, name)
	if err != nil {
		return err
	}
	return b.routines.Delete(ctx, actor, repoID, name)
}

// RunRoutine queues a job for a routine now.
func (b *BoardService) RunRoutine(
	ctx context.Context,
	actor domain.Actor,
	repoID uuid.UUID,
	name string,
) (*domain.Job, error) {
	actor, err := b.routineActor(ctx, actor, repoID, name)
	if err != nil {
		return nil, err
	}
	return b.routines.Run(ctx, actor, repoID, name)
}

// routineActor is the actor as allowed to manage routines. A job's account may,
// but not the routine its own job runs for, so a routine can't re-run or
// reconfigure itself. Its notices name the job and its task.
func (b *BoardService) routineActor(
	ctx context.Context,
	actor domain.Actor,
	repoID uuid.UUID,
	routine string,
) (domain.Actor, error) {
	if actor.Kind != domain.ActorAgent {
		return actor, nil
	}
	userID, err := uuid.Parse(actor.ID)
	if err != nil {
		return actor, forbidden("this tool is for agent accounts only")
	}
	job, err := b.accounts.JobOf(ctx, userID)
	if err != nil {
		return actor, err
	}
	if job == nil {
		return actor, nil
	}
	if job.Routine != "" && job.Routine == routine && job.RepoID == repoID {
		return actor, forbidden("a job can't run or change the routine it runs for")
	}
	actor.Via = "job " + job.ID.String()[:shortJobID]
	if job.TaskNumber > 0 {
		actor.Via += " on T-" + strconv.FormatInt(job.TaskNumber, 10)
	}
	return actor, nil
}

// sliceDropped is the labels a slice never inherits or takes from its caller: the
// ones that start work in Ready or on the maintenance track, and the epic marker
// that makes pickup skip a task.
func sliceDropped() []string {
	return []string{
		"bug", SandboxLabel, "factory-retro", routineFoundLabel, domain.LabelSpike, "epic",
	}
}

// CreateSlice files a slice of the job's own task. The slice inherits the parent's
// labels and gets a "Part of" line and, when dependsOn names tasks, a "Depends on"
// line pickup reads. It always starts in Ready, since the parent waits on its
// slices and a Backlog slice would never run; that needs the Depends on line, or
// the slice being the first of the parent.
func (b *BoardService) CreateSlice(
	ctx context.Context,
	actor domain.Actor,
	in TaskInput,
	dependsOn []string,
) (*domain.Task, error) {
	sc, err := b.scopeOf(ctx, actor)
	if err != nil {
		return nil, err
	}
	if !sc.confined() {
		return nil, forbidden("only a job can slice its own task")
	}
	parent, _, err := b.tasks.Get(ctx, sc.task)
	if err != nil {
		return nil, err
	}
	in.Labels = sliceLabels(parent.Labels, in.Labels)
	numbers, err := b.sliceDependencies(ctx, dependsOn)
	if err != nil {
		return nil, err
	}
	in.Status = domain.StatusReady
	if len(numbers) == 0 {
		first, firstErr := b.tasks.hasNoSlices(ctx, parent.Number)
		if firstErr != nil {
			return nil, firstErr
		}
		if !first {
			return nil, badRequest(
				"a slice starts in Ready only with depends_on, unless it is the first slice")
		}
	}
	in.Body = sliceBody(in.Body, parent.Title, parent.Number, numbers)
	return b.tasks.Create(ctx, actor, parent.RepoID, in)
}

// sliceLabels is the parent's labels and the caller's, less sliceDropped.
func sliceLabels(parent, own []string) []string {
	var out []string
	for _, l := range slices.Concat(parent, own) {
		if !slices.ContainsFunc(sliceDropped(), func(d string) bool {
			return strings.EqualFold(d, l)
		}) && !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return out
}

// sliceDependencies resolves task refs to their numbers, so a typo is refused.
func (b *BoardService) sliceDependencies(
	ctx context.Context,
	refs []string,
) ([]int64, error) {
	var out []int64
	for _, ref := range refs {
		id, err := b.tasks.Resolve(ctx, ref)
		if err != nil {
			return nil, err
		}
		dep, _, err := b.tasks.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, dep.Number)
	}
	return out, nil
}

// sliceBody puts the "Part of" and "Depends on" lines ahead of the slice's text.
func sliceBody(body, parentTitle string, parent int64, deps []int64) string {
	head := fmt.Sprintf("Part of %s (T-%d).", parentTitle, parent)
	if len(deps) > 0 {
		refs := make([]string, len(deps))
		for i, n := range deps {
			refs[i] = fmt.Sprintf("T-%d", n)
		}
		head += "\nDepends on: " + strings.Join(refs, ", ")
	}
	return head + "\n\n" + body
}
