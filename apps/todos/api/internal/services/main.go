// Package services holds the todos rules; storage sits behind Repository.
package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/common/api/auth"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/contexttools"
)

const (
	maxTitleRunes       = 500
	maxDescriptionRunes = 10000
	maxNameRunes        = 100
	maxColorRunes       = 32
)

// ErrInvalid marks input a caller can fix.
var ErrInvalid = errors.New("invalid")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// Repository is the storage the service depends on. Every method is scoped to
// userID, and reports another user's rows as database.ErrResourceNotFound.
type Repository interface {
	ListTasks(
		ctx context.Context, caller domain.Caller, f domain.TaskFilter,
	) ([]domain.Task, error)
	GetTask(ctx context.Context, caller domain.Caller, id uuid.UUID) (domain.Task, error)
	CreateTask(
		ctx context.Context, caller domain.Caller, id uuid.NullUUID, in domain.TaskInput,
	) (domain.Task, error)
	UpdateTask(
		ctx context.Context, caller domain.Caller, id uuid.UUID, in domain.TaskInput,
	) (domain.Task, error)
	SetTaskDone(
		ctx context.Context, caller domain.Caller, id uuid.UUID, done bool, now time.Time,
	) (domain.Task, error)
	DeleteTask(ctx context.Context, caller domain.Caller, id uuid.UUID) error

	CreateSubtask(
		ctx context.Context, caller domain.Caller, taskID uuid.UUID, id uuid.NullUUID,
		title string,
	) (domain.Subtask, error)
	UpdateSubtask(
		ctx context.Context, caller domain.Caller, id uuid.UUID, title string, done bool,
	) (domain.Subtask, error)
	DeleteSubtask(ctx context.Context, caller domain.Caller, id uuid.UUID) error

	ListProjects(ctx context.Context, caller domain.Caller) ([]domain.Project, error)
	GetProject(
		ctx context.Context, caller domain.Caller, id uuid.UUID,
	) (domain.Project, error)
	CreateProject(
		ctx context.Context, caller domain.Caller, id uuid.NullUUID,
		name, color string, locked bool,
	) (domain.Project, error)
	UpdateProject(
		ctx context.Context, caller domain.Caller, id uuid.UUID, name, color string,
	) (domain.Project, error)
	DeleteProject(ctx context.Context, caller domain.Caller, id uuid.UUID) error

	ListLabels(ctx context.Context, caller domain.Caller) ([]domain.Label, error)
	CreateLabel(
		ctx context.Context, userID string, id uuid.NullUUID, name, color string,
	) (domain.Label, error)
	UpdateLabel(
		ctx context.Context, userID string, id uuid.UUID, name, color string,
	) (domain.Label, error)
	DeleteLabel(ctx context.Context, userID string, id uuid.UUID) error

	ListSections(
		ctx context.Context, caller domain.Caller, projectID uuid.NullUUID,
	) ([]domain.Section, error)
	GetSection(
		ctx context.Context, caller domain.Caller, id uuid.UUID,
	) (domain.Section, error)
	CreateSection(
		ctx context.Context, caller domain.Caller, id uuid.NullUUID, projectID uuid.UUID,
		name string, position int,
	) (domain.Section, error)
	UpdateSection(
		ctx context.Context, caller domain.Caller, id uuid.UUID, name string, position int,
	) (domain.Section, error)
	DeleteSection(ctx context.Context, caller domain.Caller, id uuid.UUID) error

	ListComments(
		ctx context.Context, caller domain.Caller, taskID uuid.UUID,
	) ([]domain.Comment, error)
	AddComment(
		ctx context.Context, caller domain.Caller, taskID uuid.UUID, author, body string,
	) (domain.Comment, error)

	ListWebhooks(
		ctx context.Context, userID string, projectID uuid.NullUUID,
	) ([]domain.Webhook, error)
	CreateWebhook(
		ctx context.Context, userID string, projectID uuid.UUID, name string,
	) (domain.Webhook, error)
	UpdateWebhook(
		ctx context.Context, userID string, id uuid.UUID, name string,
	) (domain.Webhook, error)
	DeleteWebhook(ctx context.Context, userID string, id uuid.UUID) error
	GetWebhook(
		ctx context.Context, userID string, id uuid.UUID,
	) (domain.Webhook, error)
	FindWebhookTask(
		ctx context.Context, userID string, webhookID uuid.UUID, externalID string,
	) (domain.Task, error)
}

type Services struct {
	Auth  auth.Service
	Todos *TodosService
}

func New(repo Repository, authService auth.Service) *Services {
	return &Services{
		Auth:  authService,
		Todos: NewTodosService(repo, time.Now),
	}
}

// TodosService holds the per-user task, project, label and subtask rules.
type TodosService struct {
	repo    Repository
	now     func() time.Time
	hookMu  sync.Mutex
	oauth   HookOAuth
	pending map[string]pendingHook
}

func NewTodosService(repo Repository, now func() time.Time) *TodosService {
	return &TodosService{
		repo: repo, now: now, oauth: nil,
		hookMu: sync.Mutex{}, pending: map[string]pendingHook{},
	}
}

// validText trims s and checks it is non-empty and at most limit runes.
func validText(field, s string, limit int) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", invalid("%s is required", field)
	}
	if utf8.RuneCountInString(s) > limit {
		return "", invalid("%s is longer than %d characters", field, limit)
	}
	return s, nil
}

// caller combines the acting person with the groups and role of the signed-in
// user on ctx. Adapters may map the person to another account id, such as the
// Pocket ID subject Todos stores.
func caller(ctx context.Context, userID string) domain.Caller {
	user := contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
	if user == nil {
		return personalCaller(userID)
	}
	c := user.Caller()
	c.UserID = userID
	return c
}

// personalCaller is an owner acting without a signed-in user's groups, such as
// a webhook's own owner.
func personalCaller(userID string) domain.Caller {
	return domain.Caller{UserID: userID, Groups: []string{}, Admin: false}
}

func (s *TodosService) ListTasks(
	ctx context.Context,
	userID string,
	f domain.TaskFilter,
) ([]domain.Task, error) {
	if f.Today.IsZero() {
		f.Today = s.now().UTC()
	}
	return s.repo.ListTasks(ctx, caller(ctx, userID), f)
}

func (s *TodosService) GetTask(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) (domain.Task, error) {
	return s.repo.GetTask(ctx, caller(ctx, userID), id)
}

func (s *TodosService) CreateTask(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	in domain.TaskInput,
) (domain.Task, error) {
	in, err := normalizeTask(in)
	if err != nil {
		return domain.Task{}, err
	}
	if err = s.validateTaskSection(ctx, userID, in); err != nil {
		return domain.Task{}, err
	}
	return s.repo.CreateTask(ctx, caller(ctx, userID), id, in)
}

// UpdateTask replaces the task's editable fields.
func (s *TodosService) UpdateTask(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	in domain.TaskInput,
) (domain.Task, error) {
	in, err := normalizeTask(in)
	if err != nil {
		return domain.Task{}, err
	}
	if err = s.validateTaskSection(ctx, userID, in); err != nil {
		return domain.Task{}, err
	}
	return s.repo.UpdateTask(ctx, caller(ctx, userID), id, in)
}

func normalizeTask(in domain.TaskInput) (domain.TaskInput, error) {
	title, err := validText("title", in.Title, maxTitleRunes)
	if err != nil {
		return in, err
	}
	in.Title = title
	if in.RecurRule != "" {
		_, rule, parseErr := domain.ParseRecurrence(in.RecurRule, time.Time{})
		if parseErr != nil || rule == "" {
			return in, invalid("recur must look like \"every thursday\" or \"every 3 days\"")
		}
		in.RecurRule = rule
	}
	if utf8.RuneCountInString(in.Description) > maxDescriptionRunes {
		return in, invalid("description is longer than %d characters", maxDescriptionRunes)
	}
	if in.Priority < 0 || in.Priority > domain.MaxPriority {
		return in, invalid("priority must be between 0 and %d", domain.MaxPriority)
	}
	seen := make(map[uuid.UUID]bool, len(in.LabelIDs))
	labels := make([]uuid.UUID, 0, len(in.LabelIDs))
	for _, id := range in.LabelIDs {
		if !seen[id] {
			seen[id] = true
			labels = append(labels, id)
		}
	}
	in.LabelIDs = labels
	return in, nil
}

// SetTaskDone completes or reopens a task; completing twice keeps the first
// completion time.
func (s *TodosService) SetTaskDone(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	done bool,
) (domain.Task, error) {
	before, err := s.repo.GetTask(ctx, caller(ctx, userID), id)
	if err != nil {
		return domain.Task{}, err
	}
	now := s.now()
	task, err := s.repo.SetTaskDone(ctx, caller(ctx, userID), id, done, now)
	if err != nil {
		return domain.Task{}, err
	}
	if done && !before.Done && task.RecurRule != "" {
		if err = s.spawnNext(ctx, userID, task, now); err != nil {
			return domain.Task{}, err
		}
	}
	return task, nil
}

// spawnNext opens the next occurrence of a completed recurring task.
func (s *TodosService) spawnNext(
	ctx context.Context,
	userID string,
	task domain.Task,
	now time.Time,
) error {
	due, _ := domain.NextRecurringDue(s.day(now), task.RecurRule, 0)
	if due == nil {
		return nil
	}
	in := domain.TaskInput{
		Title:       task.Title,
		Description: task.Description,
		ProjectID:   uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		SectionID:   uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		DueDate:     due,
		Deadline:    nil,
		RecurRule:   task.RecurRule,
		Priority:    task.Priority,
		LabelIDs:    nil,
		WebhookID:   uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		ExternalID:  "",
	}
	if task.ProjectID != "" {
		pid, err := uuid.Parse(task.ProjectID)
		if err != nil {
			return err
		}
		in.ProjectID = uuid.NullUUID{UUID: pid, Valid: true}
	}
	if task.SectionID != "" {
		sid, err := uuid.Parse(task.SectionID)
		if err != nil {
			return err
		}
		in.SectionID = uuid.NullUUID{UUID: sid, Valid: true}
	}
	for _, raw := range task.LabelIDs {
		lid, err := uuid.Parse(raw)
		if err != nil {
			return err
		}
		in.LabelIDs = append(in.LabelIDs, lid)
	}
	_, err := s.repo.CreateTask(
		ctx, caller(ctx, userID), uuid.NullUUID{UUID: uuid.Nil, Valid: false}, in,
	)
	return err
}

func (s *TodosService) DeleteTask(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	return s.repo.DeleteTask(ctx, caller(ctx, userID), id)
}

func (s *TodosService) CreateSubtask(
	ctx context.Context,
	userID string,
	taskID uuid.UUID,
	id uuid.NullUUID,
	title string,
) (domain.Subtask, error) {
	title, err := validText("title", title, maxTitleRunes)
	if err != nil {
		return domain.Subtask{}, err
	}
	return s.repo.CreateSubtask(ctx, caller(ctx, userID), taskID, id, title)
}

func (s *TodosService) UpdateSubtask(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	title string,
	done bool,
) (domain.Subtask, error) {
	title, err := validText("title", title, maxTitleRunes)
	if err != nil {
		return domain.Subtask{}, err
	}
	return s.repo.UpdateSubtask(ctx, caller(ctx, userID), id, title, done)
}

func (s *TodosService) DeleteSubtask(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	return s.repo.DeleteSubtask(ctx, caller(ctx, userID), id)
}

func validTag(name, color string) (string, string, error) {
	name, err := validText("name", name, maxNameRunes)
	if err != nil {
		return "", "", err
	}
	color = strings.TrimSpace(color)
	if utf8.RuneCountInString(color) > maxColorRunes {
		return "", "", invalid("color is longer than %d characters", maxColorRunes)
	}
	return name, color, nil
}

func (s *TodosService) ListProjects(
	ctx context.Context,
	userID string,
) ([]domain.Project, error) {
	return s.repo.ListProjects(ctx, caller(ctx, userID))
}

func (s *TodosService) CreateProject(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	name, color string,
) (domain.Project, error) {
	return s.createProject(ctx, userID, id, name, color, false)
}

// CreateLockedProject creates a project on the owner's behalf that they cannot
// delete.
func (s *TodosService) CreateLockedProject(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	name, color string,
) (domain.Project, error) {
	return s.createProject(ctx, userID, id, name, color, true)
}

func (s *TodosService) createProject(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	name, color string,
	locked bool,
) (domain.Project, error) {
	name, color, err := validTag(name, color)
	if err != nil {
		return domain.Project{}, err
	}
	return s.repo.CreateProject(
		ctx, caller(ctx, userID), id, name, color, locked,
	)
}

func (s *TodosService) UpdateProject(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	name, color string,
) (domain.Project, error) {
	name, color, err := validTag(name, color)
	if err != nil {
		return domain.Project{}, err
	}
	return s.repo.UpdateProject(ctx, caller(ctx, userID), id, name, color)
}

// DeleteProject removes the project; its tasks move to the Inbox.
func (s *TodosService) DeleteProject(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	project, err := s.repo.GetProject(ctx, caller(ctx, userID), id)
	if err != nil {
		return err
	}
	if project.Locked {
		return invalid("project %q is locked", project.Name)
	}
	return s.repo.DeleteProject(ctx, caller(ctx, userID), id)
}

func (s *TodosService) ListLabels(
	ctx context.Context,
	userID string,
) ([]domain.Label, error) {
	return s.repo.ListLabels(ctx, caller(ctx, userID))
}

func (s *TodosService) CreateLabel(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	name, color string,
) (domain.Label, error) {
	name, color, err := validTag(name, color)
	if err != nil {
		return domain.Label{}, err
	}
	return s.repo.CreateLabel(ctx, userID, id, name, color)
}

func (s *TodosService) UpdateLabel(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	name, color string,
) (domain.Label, error) {
	name, color, err := validTag(name, color)
	if err != nil {
		return domain.Label{}, err
	}
	return s.repo.UpdateLabel(ctx, userID, id, name, color)
}

func (s *TodosService) DeleteLabel(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	return s.repo.DeleteLabel(ctx, userID, id)
}
