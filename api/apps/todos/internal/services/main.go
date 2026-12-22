// Package services holds the todos rules; storage sits behind the *Store roles.
package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/internal/models"
	"tools.xdoubleu.com/internal/platform/auth"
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

// The storage roles TodosService depends on. Every method is scoped to userID,
// and reports another user's rows as database.ErrResourceNotFound.

// TaskStore stores tasks.
type TaskStore interface {
	ListTasks(
		ctx context.Context, userID string, f models.TaskFilter,
	) ([]models.Task, error)
	GetTask(ctx context.Context, userID string, id uuid.UUID) (models.Task, error)
	CreateTask(
		ctx context.Context, userID string, id uuid.NullUUID, in models.TaskInput,
	) (models.Task, error)
	UpdateTask(
		ctx context.Context, userID string, id uuid.UUID, in models.TaskInput,
	) (models.Task, error)
	SetTaskDone(
		ctx context.Context, userID string, id uuid.UUID, done bool, now time.Time,
	) (models.Task, error)
	DeleteTask(ctx context.Context, userID string, id uuid.UUID) error
}

// SubtaskStore stores a task's subtasks.
type SubtaskStore interface {
	CreateSubtask(
		ctx context.Context, userID string, taskID uuid.UUID, id uuid.NullUUID, title string,
	) (models.Subtask, error)
	UpdateSubtask(
		ctx context.Context, userID string, id uuid.UUID, title string, done bool,
	) (models.Subtask, error)
	DeleteSubtask(ctx context.Context, userID string, id uuid.UUID) error
}

// ProjectStore stores projects.
type ProjectStore interface {
	ListProjects(ctx context.Context, userID string) ([]models.Project, error)
	CreateProject(
		ctx context.Context, userID string, id uuid.NullUUID, name, color string,
	) (models.Project, error)
	UpdateProject(
		ctx context.Context, userID string, id uuid.UUID, name, color string,
	) (models.Project, error)
	DeleteProject(ctx context.Context, userID string, id uuid.UUID) error
}

// LabelStore stores labels.
type LabelStore interface {
	ListLabels(ctx context.Context, userID string) ([]models.Label, error)
	CreateLabel(
		ctx context.Context, userID string, id uuid.NullUUID, name, color string,
	) (models.Label, error)
	UpdateLabel(
		ctx context.Context, userID string, id uuid.UUID, name, color string,
	) (models.Label, error)
	DeleteLabel(ctx context.Context, userID string, id uuid.UUID) error
}

// Stores is the storage TodosService needs, one field per role.
type Stores struct {
	Tasks    TaskStore
	Subtasks SubtaskStore
	Projects ProjectStore
	Labels   LabelStore
}

type Services struct {
	Auth  auth.Service
	Todos *TodosService
}

func New(stores Stores, authService auth.Service) *Services {
	return &Services{
		Auth:  authService,
		Todos: NewTodosService(stores, time.Now),
	}
}

// TodosService holds the per-user task, project, label and subtask rules.
type TodosService struct {
	tasks    TaskStore
	subtasks SubtaskStore
	projects ProjectStore
	labels   LabelStore
	now      func() time.Time
}

func NewTodosService(stores Stores, now func() time.Time) *TodosService {
	return &TodosService{
		tasks:    stores.Tasks,
		subtasks: stores.Subtasks,
		projects: stores.Projects,
		labels:   stores.Labels,
		now:      now,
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

func (s *TodosService) ListTasks(
	ctx context.Context,
	userID string,
	f models.TaskFilter,
) ([]models.Task, error) {
	if f.Today.IsZero() {
		f.Today = s.now().UTC()
	}
	return s.tasks.ListTasks(ctx, userID, f)
}

func (s *TodosService) GetTask(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) (models.Task, error) {
	return s.tasks.GetTask(ctx, userID, id)
}

func (s *TodosService) CreateTask(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	in models.TaskInput,
) (models.Task, error) {
	in, err := normalizeTask(in)
	if err != nil {
		return models.Task{}, err
	}
	return s.tasks.CreateTask(ctx, userID, id, in)
}

// UpdateTask replaces the task's editable fields.
func (s *TodosService) UpdateTask(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	in models.TaskInput,
) (models.Task, error) {
	in, err := normalizeTask(in)
	if err != nil {
		return models.Task{}, err
	}
	return s.tasks.UpdateTask(ctx, userID, id, in)
}

func normalizeTask(in models.TaskInput) (models.TaskInput, error) {
	title, err := validText("title", in.Title, maxTitleRunes)
	if err != nil {
		return in, err
	}
	in.Title = title
	if in.RecurRule != "" {
		_, rule, parseErr := parseRecurOnly(in.RecurRule, time.Time{})
		if parseErr != nil || rule == "" {
			return in, invalid("recur must look like \"every thursday\" or \"every 3 days\"")
		}
		in.RecurRule = rule
	}
	if utf8.RuneCountInString(in.Description) > maxDescriptionRunes {
		return in, invalid("description is longer than %d characters", maxDescriptionRunes)
	}
	if in.Priority < 0 || in.Priority > models.MaxPriority {
		return in, invalid("priority must be between 0 and %d", models.MaxPriority)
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
) (models.Task, error) {
	before, err := s.tasks.GetTask(ctx, userID, id)
	if err != nil {
		return models.Task{}, err
	}
	now := s.now()
	task, err := s.tasks.SetTaskDone(ctx, userID, id, done, now)
	if err != nil {
		return models.Task{}, err
	}
	if done && !before.Done && task.RecurRule != "" {
		if err = s.spawnNext(ctx, userID, task, now); err != nil {
			return models.Task{}, err
		}
	}
	return task, nil
}

// spawnNext opens the next occurrence of a completed recurring task.
func (s *TodosService) spawnNext(
	ctx context.Context,
	userID string,
	task models.Task,
	now time.Time,
) error {
	due, _ := nextRecurringDue(s.day(now), task.RecurRule, 0)
	if due == nil {
		return nil
	}
	in := models.TaskInput{
		Title:       task.Title,
		Description: task.Description,
		ProjectID:   uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		DueDate:     due,
		Deadline:    nil,
		RecurRule:   task.RecurRule,
		Priority:    task.Priority,
		LabelIDs:    nil,
	}
	if task.ProjectID != "" {
		pid, err := uuid.Parse(task.ProjectID)
		if err != nil {
			return err
		}
		in.ProjectID = uuid.NullUUID{UUID: pid, Valid: true}
	}
	for _, raw := range task.LabelIDs {
		lid, err := uuid.Parse(raw)
		if err != nil {
			return err
		}
		in.LabelIDs = append(in.LabelIDs, lid)
	}
	_, err := s.tasks.CreateTask(
		ctx, userID, uuid.NullUUID{UUID: uuid.Nil, Valid: false}, in,
	)
	return err
}

func (s *TodosService) DeleteTask(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	return s.tasks.DeleteTask(ctx, userID, id)
}

func (s *TodosService) CreateSubtask(
	ctx context.Context,
	userID string,
	taskID uuid.UUID,
	id uuid.NullUUID,
	title string,
) (models.Subtask, error) {
	title, err := validText("title", title, maxTitleRunes)
	if err != nil {
		return models.Subtask{}, err
	}
	return s.subtasks.CreateSubtask(ctx, userID, taskID, id, title)
}

func (s *TodosService) UpdateSubtask(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	title string,
	done bool,
) (models.Subtask, error) {
	title, err := validText("title", title, maxTitleRunes)
	if err != nil {
		return models.Subtask{}, err
	}
	return s.subtasks.UpdateSubtask(ctx, userID, id, title, done)
}

func (s *TodosService) DeleteSubtask(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	return s.subtasks.DeleteSubtask(ctx, userID, id)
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
) ([]models.Project, error) {
	return s.projects.ListProjects(ctx, userID)
}

func (s *TodosService) CreateProject(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	name, color string,
) (models.Project, error) {
	name, color, err := validTag(name, color)
	if err != nil {
		return models.Project{}, err
	}
	return s.projects.CreateProject(ctx, userID, id, name, color)
}

func (s *TodosService) UpdateProject(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	name, color string,
) (models.Project, error) {
	name, color, err := validTag(name, color)
	if err != nil {
		return models.Project{}, err
	}
	return s.projects.UpdateProject(ctx, userID, id, name, color)
}

// DeleteProject removes the project; its tasks move to the Inbox.
func (s *TodosService) DeleteProject(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	return s.projects.DeleteProject(ctx, userID, id)
}

func (s *TodosService) ListLabels(
	ctx context.Context,
	userID string,
) ([]models.Label, error) {
	return s.labels.ListLabels(ctx, userID)
}

func (s *TodosService) CreateLabel(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	name, color string,
) (models.Label, error) {
	name, color, err := validTag(name, color)
	if err != nil {
		return models.Label{}, err
	}
	return s.labels.CreateLabel(ctx, userID, id, name, color)
}

func (s *TodosService) UpdateLabel(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	name, color string,
) (models.Label, error) {
	name, color, err := validTag(name, color)
	if err != nil {
		return models.Label{}, err
	}
	return s.labels.UpdateLabel(ctx, userID, id, name, color)
}

func (s *TodosService) DeleteLabel(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	return s.labels.DeleteLabel(ctx, userID, id)
}
