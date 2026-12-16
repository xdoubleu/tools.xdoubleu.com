package services

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
)

const (
	maxTitleLen   = 200
	maxBodyLen    = 20000
	maxCommentLen = 10000
	maxLabels     = 10
	maxLabelLen   = 40
)

type TaskService struct {
	repo TaskStore
	// repos is how a write finds an archived repo; nil skips the check.
	repos RepoStore
}

// requireActive refuses a write to a task of an archived repo: those are read-only.
func (s *TaskService) requireActive(ctx context.Context, repoID uuid.UUID) error {
	if s.repos == nil {
		return nil
	}
	repo, err := s.repos.Get(ctx, repoID)
	if err != nil {
		return err
	}
	return activeRepo(repo)
}

// TaskInput is the editable part of a task.
type TaskInput struct {
	Title    string
	Body     string
	Priority models.Priority
	Labels   []string
	// Status is the start column on create, Backlog or Ready; "" lets the labels
	// decide (see startsReady). Update ignores it.
	Status models.Status
}

func badRequest(msg string) error {
	return &domainError{kind: ErrInvalid, msg: msg}
}

func forbidden(msg string) error {
	return &domainError{kind: ErrForbidden, msg: msg}
}

// normalise trims and validates in, defaulting an unset priority to P2.
func normalise(in TaskInput) (TaskInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	switch {
	case in.Title == "":
		return in, badRequest("title is required")
	case utf8.RuneCountInString(in.Title) > maxTitleLen:
		return in, badRequest("title is too long")
	case utf8.RuneCountInString(in.Body) > maxBodyLen:
		return in, badRequest("body is too long")
	}
	if in.Priority == "" {
		in.Priority = models.PriorityP2
	}
	if !in.Priority.Valid() {
		return in, badRequest("invalid priority")
	}

	labels := []string{}
	seen := map[string]bool{}
	for _, l := range in.Labels {
		l = strings.TrimSpace(l)
		if l == "" || seen[l] {
			continue
		}
		if utf8.RuneCountInString(l) > maxLabelLen {
			return in, badRequest("label is too long")
		}
		seen[l] = true
		labels = append(labels, l)
	}
	if len(labels) > maxLabels {
		return in, badRequest("too many labels")
	}
	in.Labels = labels
	return in, nil
}

func normaliseComment(body string) (string, error) {
	body = strings.TrimSpace(body)
	switch {
	case body == "":
		return "", badRequest("comment is required")
	case utf8.RuneCountInString(body) > maxCommentLen:
		return "", badRequest("comment is too long")
	}
	return body, nil
}

// List returns tasks without their bodies, limited to those whose title or body
// contains query (ignoring case) when it is not empty.
func (s *TaskService) List(ctx context.Context, query string) ([]models.Task, error) {
	return s.repo.List(ctx, query)
}

// Find is List narrowed by a filter, run in SQL.
func (s *TaskService) Find(
	ctx context.Context,
	f models.TaskFilter,
) ([]models.Task, error) {
	return s.repo.Find(ctx, f)
}

// Resolve turns a task reference ("T-142", "142" or a legacy UUID) into its key.
func (s *TaskService) Resolve(ctx context.Context, ref string) (uuid.UUID, error) {
	id, err := s.repo.Resolve(ctx, ref)
	if errors.Is(err, models.ErrInvalidTaskRef) {
		return uuid.Nil, badRequest("invalid task id")
	}
	return id, err
}

// Get returns a task with its comments.
func (s *TaskService) Get(
	ctx context.Context,
	id uuid.UUID,
) (*models.Task, []models.Comment, error) {
	task, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	comments, err := s.repo.Comments(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	return task, comments, nil
}

// Create adds a task for a repo in its startColumn; an unknown repo is not found.
func (s *TaskService) Create(
	ctx context.Context,
	actor models.Actor,
	repoID uuid.UUID,
	in TaskInput,
) (*models.Task, error) {
	in, err := normalise(in)
	if err != nil {
		return nil, err
	}
	if err = s.requireActive(ctx, repoID); err != nil {
		return nil, err
	}
	status, err := startColumn(actor, in)
	if err != nil {
		return nil, err
	}
	task, err := s.repo.Create(ctx, models.Task{
		ID:             uuid.Nil,
		Number:         0,
		RepoID:         repoID,
		Title:          in.Title,
		Body:           in.Body,
		Status:         status,
		Priority:       in.Priority,
		Labels:         in.Labels,
		CreatedBy:      "",
		CreatedAt:      time.Time{},
		UpdatedAt:      time.Time{},
		CommentCount:   0,
		PRURL:          "",
		PRState:        "",
		PRCI:           "",
		PRMergeable:    "",
		PRReview:       "",
		PickupApproved: false,
		PickupBlocked:  "",
		MergeSHA:       "",
		Deploy:         "",
		DeployReason:   "",
		Wait:           nil,
		Signals:        nil,
	}, actor)
	if err != nil || status != models.StatusReady || actor.Kind != models.ActorAgent {
		return task, err
	}
	// Ready is the approval to start work, so the board shows which agent gave it.
	if _, err = s.repo.AddComment(
		ctx, task.ID, actor.String(), "Created in Ready by "+actor.String(),
	); err != nil {
		return nil, err
	}
	return task, nil
}

// startColumn is the column a new task starts in: the one asked for, Backlog or
// Ready, else Ready when startsReady, else Backlog. Ready takes the same checks
// as a move there.
func startColumn(actor models.Actor, in TaskInput) (models.Status, error) {
	switch in.Status {
	case "":
		if startsReady(actor, in) {
			return models.StatusReady, nil
		}
		return models.StatusBacklog, nil
	case models.StatusBacklog:
		return in.Status, nil
	case models.StatusReady:
		if err := checkMove(actor, in.Status); err != nil {
			return "", err
		}
		if models.HasLabel(in.Labels, models.LabelSpike) {
			return "", forbidden(models.SpikeReadyMessage)
		}
		return in.Status, checkRenderable(in.Title, in.Body)
	case models.StatusWaiting, models.StatusInProgress, models.StatusInReview,
		models.StatusNeedsYou, models.StatusTesting, models.StatusDone:
	}
	return "", badRequest("a task starts in backlog or ready")
}

// startsReady reports whether an agent's new task skips Backlog: it carries a
// defect (bug), factory-retro or routine-found label and its text is renderable. Of the
// runner's tasks only sandbox ones do, so the next job gets a fixed sandbox.
func startsReady(actor models.Actor, in TaskInput) bool {
	if actor.Kind != models.ActorAgent {
		return false
	}
	runner := strings.HasPrefix(actor.ID, "runner:")
	if runner && !models.HasLabel(in.Labels, SandboxLabel) {
		return false
	}
	return isFinding(in.Labels) && checkRenderable(in.Title, in.Body) == nil
}

// isFinding reports whether labels mark a task as a finding (a bug, a retro
// finding or a routine's find) rather than a plan.
func isFinding(labels []string) bool {
	return slices.ContainsFunc(labels, func(l string) bool {
		return strings.EqualFold(l, "bug") || strings.EqualFold(l, retroLabel) ||
			strings.EqualFold(l, routineFoundLabel)
	})
}

// Update replaces a task's title, body, priority and labels.
func (s *TaskService) Update(
	ctx context.Context,
	actor models.Actor,
	id uuid.UUID,
	in TaskInput,
) (*models.Task, error) {
	in, err := normalise(in)
	if err != nil {
		return nil, err
	}
	current, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err = s.requireActive(ctx, current.RepoID); err != nil {
		return nil, err
	}
	return s.repo.Update(ctx, models.Task{
		ID:             id,
		Number:         0,
		RepoID:         uuid.Nil,
		Title:          in.Title,
		Body:           in.Body,
		Status:         "",
		Priority:       in.Priority,
		Labels:         in.Labels,
		CreatedBy:      "",
		CreatedAt:      time.Time{},
		UpdatedAt:      time.Time{},
		CommentCount:   0,
		PRURL:          "",
		PRState:        "",
		PRCI:           "",
		PRMergeable:    "",
		PRReview:       "",
		PickupApproved: false,
		PickupBlocked:  "",
		MergeSHA:       "",
		Deploy:         "",
		DeployReason:   "",
		Wait:           nil,
		Signals:        nil,
	}, actor)
}

// checkMove rejects an unknown column, and Ready for anyone but an agent
// account or an admin.
func checkMove(actor models.Actor, status models.Status) error {
	if !status.Valid() {
		return badRequest("invalid status")
	}
	if status == models.StatusReady && !actor.CanMoveToReady() {
		return forbidden("only an agent or an admin can mark a task Ready")
	}
	return nil
}

// Move changes a task's column, recording the actor, and ends its wait. A move
// into Waiting goes through MoveWaiting.
func (s *TaskService) Move(
	ctx context.Context,
	actor models.Actor,
	id uuid.UUID,
	status models.Status,
) (*models.Task, error) {
	return s.MoveWaiting(ctx, actor, id, status, nil)
}

// MoveWaiting is Move with the wait a move into Waiting sets: the task keeps its
// column and takes the wait. That move is refused without one.
func (s *TaskService) MoveWaiting(
	ctx context.Context,
	actor models.Actor,
	id uuid.UUID,
	status models.Status,
	wait *models.WaitParams,
) (*models.Task, error) {
	if err := checkMove(actor, status); err != nil {
		return nil, err
	}
	if err := checkWait(status, wait); err != nil {
		return nil, err
	}
	current, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err = s.requireActive(ctx, current.RepoID); err != nil {
		return nil, err
	}
	if status == models.StatusReady {
		if models.HasLabel(current.Labels, models.LabelSpike) {
			return nil, forbidden(models.SpikeReadyMessage)
		}
		if err = checkRenderable(current.Title, current.Body); err != nil {
			return nil, err
		}
		if err = s.checkDependencies(ctx, current.Body); err != nil {
			return nil, err
		}
	}
	if wait != nil {
		return s.setWait(ctx, actor, id, wait)
	}
	task, err := moveStage(ctx, s.repo, id, status)
	if err != nil || status != models.StatusReady {
		return task, err
	}
	if actor.Kind != models.ActorAgent {
		if actor.IsHuman() && current.Status == models.StatusNeedsYou {
			_, err = s.repo.AddComment(ctx, id, models.EnvFaultResetAuthor,
				"Moved to Ready by "+actor.String()+": the runner fault count starts again")
		}
		return task, err
	}
	// Ready is the approval to start work, so the board shows which agent gave it.
	if _, err = s.repo.AddComment(
		ctx, id, actor.String(), "Moved to Ready by "+actor.String(),
	); err != nil {
		return nil, err
	}
	return task, nil
}

// setWait puts a wait on the task where it stands: a wait is an overlay on its
// column, never a column of its own.
func (s *TaskService) setWait(
	ctx context.Context,
	actor models.Actor,
	id uuid.UUID,
	wait *models.WaitParams,
) (*models.Task, error) {
	if err := s.repo.SetWait(ctx, id, *wait, actor); err != nil {
		return nil, err
	}
	return s.repo.Get(ctx, id)
}

// checkWait rejects a wait on any move but one into Waiting, a move into Waiting
// without a usable one.
func checkWait(status models.Status, w *models.WaitParams) error {
	if status != models.StatusWaiting {
		if w != nil {
			return badRequest("a wait goes only with a move into Waiting")
		}
		return nil
	}
	switch {
	case w == nil || strings.TrimSpace(w.Text) == "":
		return badRequest("a move into Waiting needs a wait with a reason")
	case !w.Kind.Valid():
		return badRequest("wait kind must be tasks, deploy or owner")
	case w.Kind == models.WaitPullRequest:
		return badRequest("a wait on a pull request is set by the factory, not a move")
	case w.Kind == models.WaitTasks && len(w.TaskNumbers) == 0:
		return badRequest("a wait on tasks names the tasks")
	case w.Kind == models.WaitOwner && len(w.TaskNumbers) > 0:
		return badRequest("a wait on the owner names no tasks")
	}
	return nil
}

// Comment adds a comment to a task.
func (s *TaskService) Comment(
	ctx context.Context,
	actor models.Actor,
	id uuid.UUID,
	body string,
) (*models.Comment, error) {
	body, err := normaliseComment(body)
	if err != nil {
		return nil, err
	}
	c, err := s.repo.AddComment(ctx, id, actor.String(), body)
	if err != nil {
		return nil, err
	}
	if actor.IsHuman() {
		if err = ClearOwnerWait(ctx, s.repo, id); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// ClearOwnerWait ends a wait on the owner, as the owner's answer or comment
// does; the task keeps its column and pickup takes it up again. Any other wait
// is left alone.
func ClearOwnerWait(ctx context.Context, store TaskStore, id uuid.UUID) error {
	task, err := store.Get(ctx, id)
	if err != nil || task.Wait == nil || task.Wait.Kind != models.WaitOwner {
		return err
	}
	return store.ClearWait(ctx, id)
}

// hasNoSlices reports whether no task is yet "Part of" the numbered one. The list
// carries no bodies, so only the tasks naming it are read.
func (s *TaskService) hasNoSlices(ctx context.Context, number int64) (bool, error) {
	marker := fmt.Sprintf("(T-%d).", number)
	named, err := s.repo.List(ctx, marker)
	if err != nil {
		return false, err
	}
	for i := range named {
		task, getErr := s.repo.Get(ctx, named[i].ID)
		if getErr != nil {
			return false, getErr
		}
		first, _, _ := strings.Cut(task.Body, "\n")
		if strings.HasPrefix(first, "Part of ") && strings.Contains(first, marker) {
			return false, nil
		}
	}
	return true, nil
}

// moveStage moves a task to a column and ends its wait: the store keeps a wait
// across a move.
func moveStage(
	ctx context.Context,
	store TaskStore,
	id uuid.UUID,
	status models.Status,
) (*models.Task, error) {
	task, err := store.Move(ctx, id, status)
	if err != nil || task.Wait == nil {
		return task, err
	}
	if err = store.ClearWait(ctx, id); err != nil {
		return nil, err
	}
	task.Wait = nil
	return task, nil
}
