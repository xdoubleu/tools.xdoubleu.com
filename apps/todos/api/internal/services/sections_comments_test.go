//nolint:exhaustruct // test inputs set only the fields under test
package services_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/apps/todos/api/internal/services"
	"tools.xdoubleu.com/common/api/kit/database"
)

//nolint:funlen // one flow covers the rules
func TestSectionsAndCommentsRules(t *testing.T) {
	ctx := context.Background()
	f := newTestService(t)
	s := f.svc
	owner := userID
	other := uuid.NewString()

	project, err := s.CreateProject(ctx, owner, noID(), "Home", "")
	require.NoError(t, err)
	projectID := uuid.MustParse(project.ID)
	otherProject, err := s.CreateProject(ctx, owner, noID(), "Work", "")
	require.NoError(t, err)
	otherID := uuid.MustParse(otherProject.ID)

	_, err = s.CreateSection(ctx, owner, noID(), uuid.Nil, "Todo", 0)
	require.ErrorIs(t, err, services.ErrInvalid)
	_, err = s.CreateSection(ctx, owner, noID(), projectID, " ", 0)
	require.ErrorIs(t, err, services.ErrInvalid)

	section, err := s.CreateSection(ctx, owner, noID(), projectID, "Todo", 2)
	require.NoError(t, err)
	assert.Equal(t, project.ID, section.ProjectID)
	assert.Equal(t, "Todo", section.Name)
	assert.Equal(t, 2, section.Position)

	got, err := s.GetSection(ctx, owner, uuid.MustParse(section.ID))
	require.NoError(t, err)
	assert.Equal(t, section, got)
	_, err = s.GetSection(ctx, owner, uuid.New())
	require.ErrorIs(t, err, database.ErrResourceNotFound)
	_, err = s.GetSection(ctx, other, uuid.MustParse(section.ID))
	require.ErrorIs(t, err, database.ErrResourceNotFound)

	list, err := s.ListSections(ctx, owner, uuid.NullUUID{UUID: projectID, Valid: true})
	require.NoError(t, err)
	assert.Equal(t, []domain.Section{section}, list)

	_, err = s.UpdateSection(ctx, owner, uuid.MustParse(section.ID), "", 0)
	require.ErrorIs(t, err, services.ErrInvalid)
	updated, err := s.UpdateSection(ctx, owner, uuid.MustParse(section.ID), "Doing", 1)
	require.NoError(t, err)
	assert.Equal(t, "Doing", updated.Name)
	assert.Equal(t, 1, updated.Position)
	err = s.DeleteSection(ctx, owner, uuid.New())
	require.ErrorIs(t, err, database.ErrResourceNotFound)

	sectionID := uuid.NullUUID{UUID: uuid.MustParse(section.ID), Valid: true}
	//nolint:exhaustruct //only the fields under test
	_, err = s.CreateTask(ctx, owner, noID(), domain.TaskInput{
		Title: "x", SectionID: sectionID,
	})
	require.ErrorIs(t, err, services.ErrInvalid)
	//nolint:exhaustruct //only the fields under test
	_, err = s.CreateTask(ctx, owner, noID(), domain.TaskInput{
		Title:     "x",
		ProjectID: uuid.NullUUID{UUID: otherID, Valid: true},
		SectionID: sectionID,
	})
	require.ErrorIs(t, err, services.ErrInvalid)
	//nolint:exhaustruct //only the fields under test
	task, err := s.CreateTask(ctx, owner, noID(), domain.TaskInput{
		Title:     "x",
		ProjectID: uuid.NullUUID{UUID: projectID, Valid: true},
		SectionID: sectionID,
	})
	require.NoError(t, err)
	assert.Equal(t, section.ID, task.SectionID)

	taskID := uuid.MustParse(task.ID)
	_, err = s.AddComment(ctx, owner, taskID, "me", " ")
	require.ErrorIs(t, err, services.ErrInvalid)
	_, err = s.AddComment(ctx, owner, uuid.New(), "me", "x")
	require.ErrorIs(t, err, database.ErrResourceNotFound)
	comment, err := s.AddComment(ctx, owner, taskID, "me", " hello ")
	require.NoError(t, err)
	assert.Equal(t, "hello", comment.Body)
	comments, err := s.ListComments(ctx, owner, taskID)
	require.NoError(t, err)
	assert.Equal(t, []domain.Comment{comment}, comments)
	_, err = s.ListComments(ctx, owner, uuid.New())
	require.ErrorIs(t, err, database.ErrResourceNotFound)
	_, err = s.ListComments(ctx, other, taskID)
	require.ErrorIs(t, err, database.ErrResourceNotFound)

	err = s.DeleteSection(ctx, owner, uuid.MustParse(section.ID))
	require.NoError(t, err)
	left, err := s.ListSections(ctx, owner, uuid.NullUUID{UUID: projectID, Valid: true})
	require.NoError(t, err)
	assert.Empty(t, left)
}
