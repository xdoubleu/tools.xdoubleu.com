package services_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/todos/api/internal/services"
)

//nolint:funlen // one flow covers the rules
func TestQuickAddRules(t *testing.T) {
	ctx := context.Background()
	f := newTestService(t)
	s := f.svc
	today := time.Date(2026, 5, 8, 12, 0, 0, 0, time.UTC)

	work, err := s.CreateProject(ctx, userID, noID(), "Work", "")
	require.NoError(t, err)
	docs, err := s.CreateLabel(ctx, userID, noID(), "Docs", "")
	require.NoError(t, err)

	task, err := s.QuickAdd(
		ctx, userID, noID(),
		"Write docs #work @DOCS @urgent p1 tomorrow", today,
	)
	require.NoError(t, err)
	assert.Equal(t, "Write docs", task.Title)
	assert.Equal(t, work.ID, task.ProjectID)
	assert.Equal(t, 4, task.Priority)
	require.NotNil(t, task.DueDate)
	assert.Equal(t, "2026-05-09", task.DueDate.Format(time.DateOnly))
	assert.Contains(t, task.LabelIDs, docs.ID)
	assert.Len(t, task.LabelIDs, 2)

	// A quick add that cannot be validated creates no projects or labels.
	projectsBefore, err := s.ListProjects(ctx, userID)
	require.NoError(t, err)
	labelsBefore, err := s.ListLabels(ctx, userID)
	require.NoError(t, err)
	_, err = s.QuickAdd(ctx, userID, noID(), "#BrandNew", today)
	require.ErrorIs(t, err, services.ErrInvalid)
	projectsAfter, err := s.ListProjects(ctx, userID)
	require.NoError(t, err)
	labelsAfter, err := s.ListLabels(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, projectsBefore, projectsAfter)
	assert.Equal(t, labelsBefore, labelsAfter)

	created, err := s.QuickAdd(
		ctx, userID, noID(), "Review #BrandNew @Fresh every 3 days", today,
	)
	require.NoError(t, err)
	assert.Equal(t, "Review", created.Title)
	assert.Equal(t, "days:3", created.RecurRule)
	require.NotNil(t, created.DueDate)
	assert.Equal(t, "2026-05-11", created.DueDate.Format(time.DateOnly))
	projects, err := s.ListProjects(ctx, userID)
	require.NoError(t, err)
	require.Len(t, projects, 2)
	var projectName string
	for _, p := range projects {
		if p.ID == created.ProjectID {
			projectName = p.Name
			assert.True(t, p.Locked)
		}
	}
	assert.Equal(t, "BrandNew", projectName)
	labels, err := s.ListLabels(ctx, userID)
	require.NoError(t, err)
	require.Len(t, labels, 3)
	var labelName string
	for _, l := range labels {
		if len(created.LabelIDs) == 1 && l.ID == created.LabelIDs[0] {
			labelName = l.Name
		}
	}
	assert.Equal(t, "Fresh", labelName)

	// The zero date uses the service clock in UTC.
	call, err := s.QuickAdd(ctx, userID, noID(), "Call tomorrow", time.Time{})
	require.NoError(t, err)
	require.NotNil(t, call.DueDate)
	assert.Equal(t, "2026-05-09", call.DueDate.Format(time.DateOnly))

	// A replay with the same id returns the same task.
	id := uuid.New()
	once, err := s.QuickAdd(
		ctx, userID, uuid.NullUUID{UUID: id, Valid: true}, "Same", today,
	)
	require.NoError(t, err)
	twice, err := s.QuickAdd(
		ctx, userID, uuid.NullUUID{UUID: id, Valid: true}, "Same", today,
	)
	require.NoError(t, err)
	assert.Equal(t, once.ID, twice.ID)
}
