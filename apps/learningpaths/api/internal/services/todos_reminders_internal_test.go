//nolint:exhaustruct // sparse fixtures
package services

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
	todoclient "tools.xdoubleu.com/common/api/clients/todos"
	"tools.xdoubleu.com/common/api/kit/logging"
)

type fakeTodoClient struct {
	projects []todoclient.Project
	tasks    map[string][]todoclient.Task
	created  []todoclient.NewTask
	deleted  []string
	key      bool
}

func (f *fakeTodoClient) Configured() bool { return f.key }

func (f *fakeTodoClient) ListProjects(
	context.Context, string,
) ([]todoclient.Project, error) {
	return f.projects, nil
}

func (f *fakeTodoClient) CreateProject(
	_ context.Context, _, name string,
) (todoclient.Project, error) {
	p := todoclient.Project{ID: "proj-new", Name: name}
	f.projects = append(f.projects, p)
	return p, nil
}

func (f *fakeTodoClient) ListTasks(
	_ context.Context, _, _, view string,
) ([]todoclient.Task, error) {
	return f.tasks[view], nil
}

func (f *fakeTodoClient) CreateTask(
	_ context.Context, _ string, task todoclient.NewTask,
) (todoclient.Task, error) {
	f.created = append(f.created, task)
	return todoclient.Task{ID: task.ID, Title: task.Title}, nil
}

func (f *fakeTodoClient) DeleteTask(_ context.Context, _, id string) error {
	f.deleted = append(f.deleted, id)
	return nil
}

func TestTodosRemindersReadsCompletionAndCreatesNextItem(t *testing.T) {
	item1 := domain.Item{ID: uuid.New(), Type: "read", Description: "First"}
	item2 := domain.Item{ID: uuid.New(), Type: "read", Description: "Second"}
	path := &domain.LearningPath{ID: uuid.New(), UserID: "owner", Title: "Go"}
	store := &fakeLearningPathsStore{
		paths: []*domain.LearningPath{path},
		modulesByPath: map[uuid.UUID][]domain.Module{
			path.ID: {{Title: "M1", Items: []domain.Item{item1, item2}}},
		},
	}
	client := &fakeTodoClient{
		key:      true,
		projects: []todoclient.Project{{ID: "p1", Name: ReminderProjectName}},
		tasks: map[string][]todoclient.Task{
			"done": {{ID: item1.ID.String(), Title: "First", Done: true}},
		},
	}
	reminders := NewTodosReminders(store, client, logging.NewNopLogger())
	require.NoError(t, reminders.SyncUser(t.Context(), "owner"))

	assert.True(t, store.progressRecorded)
	assert.True(t, store.progressCompletedTo)
	require.Len(t, client.created, 1)
	assert.Equal(t, item2.ID.String(), client.created[0].ID)
	assert.Equal(t, "Second", client.created[0].Title)
	assert.Contains(t, client.deleted, item1.ID.String())
}

func TestTodosRemindersNoKeyIsANoOp(t *testing.T) {
	store := &fakeLearningPathsStore{}
	client := &fakeTodoClient{key: false}
	reminders := NewTodosReminders(store, client, logging.NewNopLogger())
	require.NoError(t, reminders.SyncUser(t.Context(), "owner"))
	require.NoError(t, reminders.ResyncAll(t.Context()))
	require.NoError(t, reminders.ClearTasks(t.Context(), "owner", nil))
}

func TestTodosRemindersClearTasksDeletesByItemID(t *testing.T) {
	id := uuid.New()
	client := &fakeTodoClient{key: true}
	reminders := NewTodosReminders(
		&fakeLearningPathsStore{}, client, logging.NewNopLogger(),
	)
	require.NoError(t, reminders.ClearTasks(t.Context(), "owner", []domain.Module{{
		Items: []domain.Item{{ID: id}},
	}}))
	assert.Equal(t, []string{id.String()}, client.deleted)
}

func TestTodosRemindersResyncAllCreatesProjectAndTask(t *testing.T) {
	item := domain.Item{ID: uuid.New(), Type: "read", Description: "First"}
	path := &domain.LearningPath{ID: uuid.New(), UserID: "owner", Title: "Go"}
	store := &fakeLearningPathsStore{
		paths:         []*domain.LearningPath{path},
		syncUserIDs:   []string{"owner"},
		modulesByPath: map[uuid.UUID][]domain.Module{path.ID: {{Items: []domain.Item{item}}}},
	}
	client := &fakeTodoClient{key: true}
	reminders := NewTodosReminders(store, client, logging.NewNopLogger())
	reminders.SetResolver(func(
		context.Context, string, []domain.Module,
	) error {
		return nil
	})
	require.NoError(t, reminders.ResyncAll(t.Context()))
	assert.Len(t, client.projects, 1)
	require.Len(t, client.created, 1)
	assert.Equal(t, item.ID.String(), client.created[0].ID)
}

func TestTodosRemindersDeletePath(t *testing.T) {
	id := uuid.New()
	client := &fakeTodoClient{key: true}
	reminders := NewTodosReminders(
		&fakeLearningPathsStore{}, client, logging.NewNopLogger(),
	)
	require.NoError(t, reminders.DeletePath(
		t.Context(), "owner", &domain.LearningPath{}, []domain.Module{{
			Items: []domain.Item{{ID: id}},
		}},
	))
	assert.Equal(t, []string{id.String()}, client.deleted)
}

func TestTodosRemindersKeepsSelectedOpenTaskAndClearsOthers(t *testing.T) {
	item1 := domain.Item{ID: uuid.New(), Type: "read", Description: "First"}
	item2 := domain.Item{ID: uuid.New(), Type: "read", Description: "Second"}
	path := &domain.LearningPath{ID: uuid.New(), UserID: "owner", Title: "Go"}
	store := &fakeLearningPathsStore{
		paths: []*domain.LearningPath{path},
		modulesByPath: map[uuid.UUID][]domain.Module{
			path.ID: {{Items: []domain.Item{item1, item2}}},
		},
	}
	client := &fakeTodoClient{
		key:      true,
		projects: []todoclient.Project{{ID: "p1", Name: ReminderProjectName}},
		tasks: map[string][]todoclient.Task{
			"open": {
				{ID: item1.ID.String(), Title: "First"},
				{ID: item2.ID.String(), Title: "Second"},
			},
		},
	}
	reminders := NewTodosReminders(store, client, logging.NewNopLogger())
	require.NoError(t, reminders.SyncUser(t.Context(), "owner"))
	assert.Empty(t, client.created)
	assert.Equal(t, []string{item2.ID.String()}, client.deleted)
}

func TestTodosRemindersDeletePathWithoutKey(t *testing.T) {
	reminders := NewTodosReminders(
		&fakeLearningPathsStore{}, &fakeTodoClient{key: false},
		logging.NewNopLogger(),
	)
	require.NoError(t, reminders.DeletePath(
		t.Context(), "owner", &domain.LearningPath{}, nil,
	))
}

func TestResolveItemLinksEmpty(t *testing.T) {
	svc := newTestService(&fakeLearningPathsStore{})
	require.NoError(t, svc.ResolveItemLinks(t.Context(), "owner", nil))
}

func TestTodosRemindersTaskRecurrenceFollowsSchedule(t *testing.T) {
	item := domain.Item{ID: uuid.New(), Type: "read", Description: "First"}
	path := &domain.LearningPath{
		ID: uuid.New(), UserID: "owner", Title: "Go",
		ReminderSchedules: map[string]string{"read": "every day at 20:00"},
	}
	store := &fakeLearningPathsStore{
		paths: []*domain.LearningPath{path},
		modulesByPath: map[uuid.UUID][]domain.Module{
			path.ID: {{Items: []domain.Item{item}}},
		},
	}
	client := &fakeTodoClient{
		key:      true,
		projects: []todoclient.Project{{ID: "p1", Name: ReminderProjectName}},
	}
	reminders := NewTodosReminders(store, client, logging.NewNopLogger())
	require.NoError(t, reminders.SyncUser(t.Context(), "owner"))
	require.Len(t, client.created, 1)
	assert.Equal(t, "every day", client.created[0].Recur)
}

func TestTodosRemindersReplacesOpenTaskWithoutRecurrence(t *testing.T) {
	item := domain.Item{ID: uuid.New(), Type: "read", Description: "First"}
	path := &domain.LearningPath{
		ID: uuid.New(), UserID: "owner", Title: "Go",
		ReminderSchedules: map[string]string{"read": "every sat at 10:00"},
	}
	store := &fakeLearningPathsStore{
		paths: []*domain.LearningPath{path},
		modulesByPath: map[uuid.UUID][]domain.Module{
			path.ID: {{Items: []domain.Item{item}}},
		},
	}
	client := &fakeTodoClient{
		key:      true,
		projects: []todoclient.Project{{ID: "p1", Name: ReminderProjectName}},
		tasks: map[string][]todoclient.Task{
			"open": {{ID: item.ID.String(), Title: "First"}},
		},
	}
	reminders := NewTodosReminders(store, client, logging.NewNopLogger())
	require.NoError(t, reminders.SyncUser(t.Context(), "owner"))
	assert.Equal(t, []string{item.ID.String()}, client.deleted)
	require.Len(t, client.created, 1)
	assert.Equal(t, "every saturday", client.created[0].Recur)
}

func TestTodosRemindersKeepsOpenTaskWithCurrentRecurrence(t *testing.T) {
	item := domain.Item{ID: uuid.New(), Type: "read", Description: "First"}
	path := &domain.LearningPath{
		ID: uuid.New(), UserID: "owner", Title: "Go",
		ReminderSchedules: map[string]string{"read": "every day at 20:00"},
	}
	store := &fakeLearningPathsStore{
		paths: []*domain.LearningPath{path},
		modulesByPath: map[uuid.UUID][]domain.Module{
			path.ID: {{Items: []domain.Item{item}}},
		},
	}
	client := &fakeTodoClient{
		key:      true,
		projects: []todoclient.Project{{ID: "p1", Name: ReminderProjectName}},
		tasks: map[string][]todoclient.Task{
			"open": {{ID: item.ID.String(), Title: "First", Recur: "every day"}},
		},
	}
	reminders := NewTodosReminders(store, client, logging.NewNopLogger())
	require.NoError(t, reminders.SyncUser(t.Context(), "owner"))
	assert.Empty(t, client.deleted)
	assert.Empty(t, client.created)
}

func TestTodosRecurrence(t *testing.T) {
	cases := map[string]string{
		"":                       "",
		"every day":              "every day",
		"every day at 20:00":     "every day",
		"daily":                  "every day",
		"weekly":                 "every 7 days",
		"every week":             "every 7 days",
		"every weekday at 08:00": "every day",
		"every mon":              "every monday",
		"every tue":              "every tuesday",
		"every weds":             "every wednesday",
		"every thurs":            "every thursday",
		"every fri":              "every friday",
		"every sat at 10:00":     "every saturday",
		"every sun":              "every sunday",
		"every 3 days":           "every 3 days",
		"every 2 weeks":          "every 14 days",
		"every first monday":     "every first monday",
		"every second tuesday":   "every second tuesday",
		"every last friday":      "every last friday",
		"tomorrow":               "",
		"next monday":            "",
		"2026-06-01":             "",
		"every 0 days":           "",
		"every 2 months":         "",
		"every snack":            "",
		"every first snack":      "",
	}
	for in, want := range cases {
		assert.Equal(t, want, todosRecurrence(in), in)
	}
}

func TestPathNextItemHelpers(t *testing.T) {
	paused := pathPlan{
		lp: &domain.LearningPath{Paused: true},
		modules: []domain.Module{{Items: []domain.Item{
			{ID: uuid.New(), Type: "read", Description: "x"},
		}}},
	}
	assert.Nil(t, pathNextItem(paused))

	done := pathPlan{
		lp: &domain.LearningPath{},
		modules: []domain.Module{{Items: []domain.Item{
			{ID: uuid.New(), Type: "read", Description: "x", Completed: true},
		}}},
	}
	assert.Nil(t, pathNextItem(done))

	later := domain.Item{ID: uuid.New(), Type: "do", Description: "later"}
	bookStarted := domain.Item{
		ID: uuid.New(), Type: "read", Description: "started",
		LinkedBook: &domain.LinkedBook{ProgressPercent: 20},
	}
	bookFurthest := domain.Item{
		ID: uuid.New(), Type: "read", Description: "furthest",
		LinkedBook: &domain.LinkedBook{ProgressPercent: 70},
	}
	plan := pathPlan{
		lp: &domain.LearningPath{},
		modules: []domain.Module{
			{Items: []domain.Item{{ID: uuid.New(), Completed: true}}},
			{Items: []domain.Item{bookStarted, bookFurthest, later}},
		},
	}
	next := pathNextItem(plan)
	require.NotNil(t, next)
	assert.Equal(t, bookFurthest.ID, next.ID)
	assert.Equal(t, 70, bookProgress(*next))
	assert.Zero(t, bookProgress(later))
}
