//nolint:exhaustruct // test inputs set only the fields under test
package services_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/apps/todos/api/internal/services"
	"tools.xdoubleu.com/common/api/kit/database"
)

func TestNormalizeTaskValidation(t *testing.T) {
	ctx := context.Background()
	f := newTestService(t)
	s := f.svc
	longText := strings.Repeat("x", 10001)
	badPriority := 5
	negativePriority := -1

	invalid := []domain.TaskInput{
		{Title: " "},
		{Title: strings.Repeat("x", 501)},
		{Title: "x", RecurRule: "tomorrow"},
		{Title: "x", Description: longText},
		{Title: "x", Priority: badPriority},
		{Title: "x", Priority: negativePriority},
	}
	for _, in := range invalid {
		_, err := s.CreateTask(ctx, userID, noID(), in)
		require.ErrorIs(t, err, services.ErrInvalid, in)
	}
	assert.Empty(t, f.repo.calls)

	label, err := s.CreateLabel(ctx, userID, noID(), "work", "")
	require.NoError(t, err)
	labelID := uuid.MustParse(label.ID)
	task, err := s.CreateTask(ctx, userID, noID(), domain.TaskInput{
		Title: "  Water  ", Description: "plants", DueDate: nil, Deadline: nil,
		RecurRule: "every thursday", Priority: 2,
		LabelIDs: []uuid.UUID{labelID, labelID},
	})
	require.NoError(t, err)
	assert.Equal(t, "Water", task.Title)
	assert.Equal(t, "weekday:4", task.RecurRule)
	assert.Equal(t, []string{label.ID}, task.LabelIDs)

	_, err = s.CreateTask(ctx, userID, noID(), domain.TaskInput{
		Title: "x", ProjectID: uuid.NullUUID{UUID: uuid.New(), Valid: true},
	})
	require.ErrorIs(t, err, database.ErrResourceNotFound)
}

func TestValidTagsAndLockedProjects(t *testing.T) {
	ctx := context.Background()
	f := newTestService(t)
	s := f.svc

	project, err := s.CreateProject(ctx, userID, noID(), " Home ", " blue ")
	require.NoError(t, err)
	assert.Equal(t, "Home", project.Name)
	assert.Equal(t, "blue", project.Color)
	_, err = s.UpdateProject(ctx, userID, uuid.MustParse(project.ID), "", "")
	require.ErrorIs(t, err, services.ErrInvalid)
	_, err = s.CreateLabel(ctx, userID, noID(), "x", strings.Repeat("c", 33))
	require.ErrorIs(t, err, services.ErrInvalid)
	_, err = s.CreateLabel(ctx, userID, noID(), " ", "")
	require.ErrorIs(t, err, services.ErrInvalid)

	locked, err := s.CreateLockedProject(ctx, userID, noID(), "System", "")
	require.NoError(t, err)
	assert.True(t, locked.Locked)
	err = s.DeleteProject(ctx, userID, uuid.MustParse(locked.ID))
	require.ErrorIs(t, err, services.ErrInvalid)

	task, err := s.CreateTask(ctx, userID, noID(), domain.TaskInput{
		Title: "x", ProjectID: uuid.NullUUID{UUID: uuid.MustParse(project.ID), Valid: true},
	})
	require.NoError(t, err)
	require.NoError(t, s.DeleteProject(ctx, userID, uuid.MustParse(project.ID)))
	left, err := s.GetTask(ctx, userID, uuid.MustParse(task.ID))
	require.NoError(t, err)
	assert.Empty(t, left.ProjectID)

	sub, err := s.CreateSubtask(ctx, userID, uuid.MustParse(task.ID), noID(), "  step  ")
	require.NoError(t, err)
	assert.Equal(t, "step", sub.Title)
	_, err = s.UpdateSubtask(ctx, userID, uuid.MustParse(sub.ID), "", false)
	require.ErrorIs(t, err, services.ErrInvalid)
	updated, err := s.UpdateSubtask(
		ctx, userID, uuid.MustParse(sub.ID), "done", true,
	)
	require.NoError(t, err)
	assert.True(t, updated.Done)
	require.NoError(t, s.DeleteSubtask(ctx, userID, uuid.MustParse(sub.ID)))
	require.ErrorIs(t, s.DeleteSubtask(ctx, userID, uuid.MustParse(sub.ID)),
		database.ErrResourceNotFound)
}

func TestSetTaskDoneSpawnsNextRecurring(t *testing.T) {
	ctx := context.Background()
	f := newTestService(t)
	s := f.svc
	project, err := s.CreateProject(ctx, userID, noID(), "Home", "")
	require.NoError(t, err)
	projectID := uuid.MustParse(project.ID)
	section, err := s.CreateSection(ctx, userID, noID(), projectID, "Todo", 0)
	require.NoError(t, err)
	label, err := s.CreateLabel(ctx, userID, noID(), "daily", "")
	require.NoError(t, err)
	labelID := uuid.MustParse(label.ID)

	task, err := s.CreateTask(ctx, userID, noID(), domain.TaskInput{
		Title: "Water", RecurRule: "every 3 days", Priority: 2,
		ProjectID: uuid.NullUUID{UUID: projectID, Valid: true},
		SectionID: uuid.NullUUID{UUID: uuid.MustParse(section.ID), Valid: true},
		LabelIDs:  []uuid.UUID{labelID},
	})
	require.NoError(t, err)
	done, err := s.SetTaskDone(ctx, userID, uuid.MustParse(task.ID), true)
	require.NoError(t, err)
	assert.True(t, done.Done)

	open, err := s.ListTasks(ctx, userID, domain.TaskFilter{
		View: domain.ViewOpen, ProjectID: uuid.NullUUID{}, LabelID: uuid.NullUUID{},
		Today: time.Time{},
	})
	require.NoError(t, err)
	require.Len(t, open, 1)
	next := open[0]
	assert.NotEqual(t, task.ID, next.ID)
	assert.Equal(t, "Water", next.Title)
	assert.Equal(t, project.ID, next.ProjectID)
	assert.Equal(t, section.ID, next.SectionID)
	assert.Equal(t, 2, next.Priority)
	assert.Equal(t, "days:3", next.RecurRule)
	assert.Equal(t, []string{label.ID}, next.LabelIDs)
	require.NotNil(t, next.DueDate)
	assert.Equal(t, "2026-05-11", next.DueDate.Format(time.DateOnly))

	// Completing a done task again does not spawn another occurrence.
	_, err = s.SetTaskDone(ctx, userID, uuid.MustParse(task.ID), true)
	require.NoError(t, err)
	assert.Len(t, f.repo.tasks, 2)

	nonRecurring, err := s.CreateTask(ctx, userID, noID(), input("one off"))
	require.NoError(t, err)
	_, err = s.SetTaskDone(ctx, userID, uuid.MustParse(nonRecurring.ID), true)
	require.NoError(t, err)
	assert.Len(t, f.repo.tasks, 3)
}
