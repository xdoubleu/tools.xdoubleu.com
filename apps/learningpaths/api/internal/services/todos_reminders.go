package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
	todoclient "tools.xdoubleu.com/common/api/clients/todos"
)

// ReminderProjectName is the user's Todos project holding learning-path reminders.
const ReminderProjectName = "Learning paths"

const (
	maxTodoTitleRunes = 500
	weekdayRuleParts  = 2
	daysPerWeek       = 7
)

// TodoReminderClient is what the reminders service needs from the Todos app.
type TodoReminderClient interface {
	Configured() bool
	ListProjects(ctx context.Context, userID string) ([]todoclient.Project, error)
	CreateProject(ctx context.Context, userID, name string) (todoclient.Project, error)
	ListTasks(
		ctx context.Context, userID, projectID, view string,
	) ([]todoclient.Task, error)
	CreateTask(
		ctx context.Context, userID string, task todoclient.NewTask,
	) (todoclient.Task, error)
	DeleteTask(ctx context.Context, userID, taskID string) error
}

// TodosReminders mirrors a path's next step into the person's Todos app and
// reads completion from it. It keeps no external accounts or tokens.
type TodosReminders struct {
	store        LearningPathsStore
	client       TodoReminderClient
	logger       *slog.Logger
	mu           sync.Mutex
	resolveItems func(
		ctx context.Context, userID string, modules []domain.Module,
	) error
}

// NewTodosReminders builds the reminders service on store and the Todos client.
func NewTodosReminders(
	store LearningPathsStore, client TodoReminderClient, logger *slog.Logger,
) *TodosReminders {
	return &TodosReminders{
		store: store, client: client, logger: logger,
		mu: sync.Mutex{}, resolveItems: nil,
	}
}

// SetResolver sets the hook that resolves book-linked item completion before a sync.
func (r *TodosReminders) SetResolver(resolve func(
	ctx context.Context, userID string, modules []domain.Module,
) error) {
	r.resolveItems = resolve
}

// ResyncAll reconciles every user with a learning path, continuing past failures.
func (r *TodosReminders) ResyncAll(ctx context.Context) error {
	if r.client == nil || !r.client.Configured() {
		return nil
	}
	userIDs, err := r.store.ListSyncUserIDs(ctx)
	if err != nil {
		return err
	}
	errs := make([]error, 0, len(userIDs))
	for _, userID := range userIDs {
		if syncErr := r.SyncUser(ctx, userID); syncErr != nil {
			errs = append(errs, fmt.Errorf("user %s: %w", userID, syncErr))
		}
	}
	return errors.Join(errs...)
}

// SyncUser reconciles userID's Todos project with every path. Completed tasks
// check their item off in the path; the next item becomes a task.
//
//nolint:gocognit,funlen // one reconciliation pass over the user's paths and tasks
func (r *TodosReminders) SyncUser(ctx context.Context, userID string) error {
	if r.client == nil || !r.client.Configured() {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	plans, err := r.loadPlans(ctx, userID)
	if err != nil {
		return err
	}
	projectID, err := r.ensureProject(ctx, userID)
	if err != nil {
		return err
	}
	openTasks, err := r.client.ListTasks(ctx, userID, projectID, "open")
	if err != nil {
		return err
	}
	doneTasks, err := r.client.ListTasks(ctx, userID, projectID, "done")
	if err != nil {
		return err
	}

	itemsByID := map[uuid.UUID]*domain.Item{}
	for _, p := range plans {
		for i := range p.modules {
			for j := range p.modules[i].Items {
				itemsByID[p.modules[i].Items[j].ID] = &p.modules[i].Items[j]
			}
		}
	}

	for _, task := range doneTasks {
		id, parseErr := uuid.Parse(task.ID)
		if parseErr != nil {
			continue
		}
		it := itemsByID[id]
		if it != nil && !it.Completed {
			if markErr := r.store.RecordItemProgress(ctx, id, userID, true); markErr != nil {
				return markErr
			}
			it.Completed = true
		}
		if delErr := r.client.DeleteTask(ctx, userID, task.ID); delErr != nil {
			return delErr
		}
	}

	openByID := map[uuid.UUID]todoclient.Task{}
	for _, task := range openTasks {
		id, parseErr := uuid.Parse(task.ID)
		if parseErr != nil {
			continue
		}
		if itemsByID[id] != nil {
			openByID[id] = task
		}
	}
	for id, it := range itemsByID {
		if _, open := openByID[id]; open {
			taskID := id.String()
			it.TodosTaskID = &taskID
		} else {
			it.TodosTaskID = nil
		}
	}

	selected := selectNextTodosItems(plans)
	if err = r.replaceStaleTasks(ctx, userID, plans, selected, openByID); err != nil {
		return err
	}
	if err = r.deleteUnselectedTasks(ctx, userID, selected, openByID); err != nil {
		return err
	}
	for _, p := range plans {
		it := pathNextItem(p)
		if it == nil || !selected[it.ID] {
			continue
		}
		if _, open := openByID[it.ID]; open {
			continue
		}
		title := shortenRunes(it.Description, maxTodoTitleRunes)
		due := p.lp.ItemDue(*it)
		description := p.lp.Title
		if due != "" {
			description += "\nReminder: " + due
		}
		if _, createErr := r.client.CreateTask(ctx, userID, todoclient.NewTask{
			ID: it.ID.String(), Title: title, Description: description,
			ProjectID: projectID, DueDate: "", Recur: todosRecurrence(due),
		}); createErr != nil {
			return createErr
		}
	}
	return nil
}

func (r *TodosReminders) deleteUnselectedTasks(
	ctx context.Context,
	userID string,
	selected map[uuid.UUID]bool,
	openByID map[uuid.UUID]todoclient.Task,
) error {
	for id := range openByID {
		if selected[id] {
			continue
		}
		if delErr := r.client.DeleteTask(ctx, userID, id.String()); delErr != nil {
			return delErr
		}
	}
	return nil
}

// replaceStaleTasks replaces selected reminder tasks whose recurrence no longer
// matches the path's schedule, so tasks created before recurrence syncing are
// repaired on the next pass.
func (r *TodosReminders) replaceStaleTasks(
	ctx context.Context,
	userID string,
	plans []pathPlan,
	selected map[uuid.UUID]bool,
	openByID map[uuid.UUID]todoclient.Task,
) error {
	for _, p := range plans {
		it := pathNextItem(p)
		if it == nil || !selected[it.ID] {
			continue
		}
		task, open := openByID[it.ID]
		if !open || task.Recur == todosRecurrence(p.lp.ItemDue(*it)) {
			continue
		}
		if delErr := r.client.DeleteTask(ctx, userID, task.ID); delErr != nil {
			return delErr
		}
		delete(openByID, it.ID)
	}
	return nil
}

func dueWeekday(name string) (string, bool) {
	switch name {
	case "mon", "monday":
		return "monday", true
	case "tue", "tues", "tuesday":
		return "tuesday", true
	case "wed", "weds", "wednesday":
		return "wednesday", true
	case "thu", "thur", "thurs", "thursday":
		return "thursday", true
	case "fri", "friday":
		return "friday", true
	case "sat", "saturday":
		return "saturday", true
	case "sun", "sunday":
		return "sunday", true
	default:
		return "", false
	}
}

func dueOrdinal(name string) bool {
	switch name {
	case "first", "second", "third", "fourth", "fifth", "last":
		return true
	default:
		return false
	}
}

// todosRecurrence converts a learning path's due string into a recurrence
// rule Todos understands, dropping any time of day.
func todosRecurrence(due string) string {
	s := strings.ToLower(strings.TrimSpace(due))
	if s == "" {
		return ""
	}
	if at := strings.Index(s, " at "); at >= 0 {
		s = strings.TrimSpace(s[:at])
	}
	s = strings.Join(strings.Fields(s), " ")
	switch s {
	case "daily":
		return "every day"
	case "weekly":
		return "every 7 days"
	}
	if !strings.HasPrefix(s, "every ") {
		return ""
	}
	rest := strings.TrimSpace(strings.TrimPrefix(s, "every "))
	if rest == "day" || rest == "weekday" {
		return "every day"
	}
	if rest == "week" {
		return "every 7 days"
	}
	parts := strings.Fields(rest)
	if len(parts) == 1 {
		if wd, ok := dueWeekday(parts[0]); ok {
			return "every " + wd
		}
		return ""
	}
	if len(parts) != weekdayRuleParts {
		return ""
	}
	if wd, ok := dueWeekday(parts[1]); ok && dueOrdinal(parts[0]) {
		return "every " + parts[0] + " " + wd
	}
	n, err := strconv.Atoi(parts[0])
	if err != nil || n <= 0 {
		return ""
	}
	switch {
	case strings.HasPrefix(parts[1], "day"):
		return fmt.Sprintf("every %d days", n)
	case strings.HasPrefix(parts[1], "week"):
		return fmt.Sprintf("every %d days", n*daysPerWeek)
	default:
		return ""
	}
}

func (r *TodosReminders) loadPlans(
	ctx context.Context, userID string,
) ([]pathPlan, error) {
	paths, err := r.store.ListForSync(ctx, userID)
	if err != nil {
		return nil, err
	}
	plans := make([]pathPlan, len(paths))
	for i := range paths {
		modules, loadErr := r.store.GetModules(ctx, paths[i].ID)
		if loadErr != nil {
			return nil, loadErr
		}
		if r.resolveItems != nil {
			if resolveErr := r.resolveItems(ctx, userID, modules); resolveErr != nil {
				return nil, resolveErr
			}
		}
		plans[i] = pathPlan{lp: &paths[i], modules: modules}
	}
	return plans, nil
}

func (r *TodosReminders) ensureProject(
	ctx context.Context, userID string,
) (string, error) {
	projects, err := r.client.ListProjects(ctx, userID)
	if err != nil {
		return "", err
	}
	for _, project := range projects {
		if project.Name == ReminderProjectName {
			return project.ID, nil
		}
	}
	created, err := r.client.CreateProject(ctx, userID, ReminderProjectName)
	if err != nil {
		return "", err
	}
	return created.ID, nil
}

// ClearTasks deletes the Todos tasks of the items' modules.
func (r *TodosReminders) ClearTasks(
	ctx context.Context, userID string, modules []domain.Module,
) error {
	if r.client == nil || !r.client.Configured() {
		return nil
	}
	return r.deleteItems(ctx, userID, modules)
}

// DeletePath removes the tasks of every item in a path being deleted.
func (r *TodosReminders) DeletePath(
	ctx context.Context, userID string,
	_ *domain.LearningPath, modules []domain.Module,
) error {
	if r.client == nil || !r.client.Configured() {
		return nil
	}
	return r.deleteItems(ctx, userID, modules)
}

func (r *TodosReminders) deleteItems(
	ctx context.Context, userID string, modules []domain.Module,
) error {
	for i := range modules {
		for j := range modules[i].Items {
			if err := r.client.DeleteTask(
				ctx, userID, modules[i].Items[j].ID.String(),
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func selectNextTodosItems(plans []pathPlan) map[uuid.UUID]bool {
	selected := map[uuid.UUID]bool{}
	taken := map[string]bool{}
	for _, holders := range []bool{true, false} {
		for i := range plans {
			it := pathNextItem(plans[i])
			if it == nil || hasTodoTask(*it) != holders {
				continue
			}
			itemType := domain.NormalizeItemType(it.Type)
			if taken[itemType] {
				continue
			}
			taken[itemType] = true
			selected[it.ID] = true
		}
	}
	return selected
}

func hasTodoTask(it domain.Item) bool {
	return it.TodosTaskID != nil && *it.TodosTaskID != ""
}

func shortenRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

// pathPlan is one path with its modules, loaded for a sync.
type pathPlan struct {
	lp      *domain.LearningPath
	modules []domain.Module
}

// activeModule returns the index of the first module with an incomplete item,
// or -1 when every module is done.
func activeModule(modules []domain.Module) int {
	for i := range modules {
		for _, it := range modules[i].Items {
			if !it.Completed {
				return i
			}
		}
	}
	return -1
}

// pathNextItem is a path's next item, or nil when paused or done: the first
// incomplete item of the active module, unless a book in that module is
// already being read, in which case the furthest-along one.
func pathNextItem(p pathPlan) *domain.Item {
	if p.lp.Paused {
		return nil
	}
	active := activeModule(p.modules)
	if active < 0 {
		return nil
	}
	items := p.modules[active].Items
	var next, started *domain.Item
	for j := range items {
		it := &items[j]
		if it.Completed {
			continue
		}
		if next == nil {
			next = it
		}
		if bookProgress(*it) > 0 &&
			(started == nil || bookProgress(*it) > bookProgress(*started)) {
			started = it
		}
	}
	if started != nil {
		return started
	}
	return next
}

// bookProgress is a linked book's reading progress, 0 when not book-linked.
func bookProgress(it domain.Item) int {
	if it.LinkedBook == nil {
		return 0
	}
	return it.LinkedBook.ProgressPercent
}
