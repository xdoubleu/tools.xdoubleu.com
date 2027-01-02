//nolint:exhaustruct // test inputs set only the fields under test
package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	tododb "tools.xdoubleu.com/apps/todos/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/todos/api/internal/services"
	"tools.xdoubleu.com/common/api/kit/database"
)

func cleanupOwner(t *testing.T, owners ...string) {
	t.Helper()
	t.Cleanup(func() {
		for _, table := range []string{
			"comments", "sections", "tasks", "webhooks", "projects", "labels",
		} {
			_, err := testDB.Exec(context.Background(),
				"DELETE FROM todos."+table+" WHERE owner_user_id = ANY($1::text[])",
				owners)
			require.NoError(t, err)
		}
	})
}

func TestSectionDeleteKeepsTask(t *testing.T) {
	ctx := context.Background()
	s := services.NewTodosService(tododb.New(testDB), time.Now)
	owner := uuid.NewString()
	cleanupOwner(t, owner)

	project, err := s.CreateProject(ctx, owner, noID(), "Home", "")
	require.NoError(t, err)
	projectID := uuid.MustParse(project.ID)
	section, err := s.CreateSection(ctx, owner, noID(), projectID, "Todo", 0)
	require.NoError(t, err)
	task, err := s.CreateTask(ctx, owner, noID(), domain.TaskInput{
		Title:     "x",
		ProjectID: uuid.NullUUID{UUID: projectID, Valid: true},
		SectionID: uuid.NullUUID{UUID: uuid.MustParse(section.ID), Valid: true},
	})
	require.NoError(t, err)
	comment, err := s.AddComment(ctx, owner, uuid.MustParse(task.ID), "me", "hello")
	require.NoError(t, err)
	comments, err := s.ListComments(ctx, owner, uuid.MustParse(task.ID))
	require.NoError(t, err)
	assert.Equal(t, []domain.Comment{comment}, comments)
	_, err = s.GetSection(ctx, owner, uuid.New())
	require.ErrorIs(t, err, database.ErrResourceNotFound)

	require.NoError(t, s.DeleteSection(ctx, owner, uuid.MustParse(section.ID)))
	left, err := s.GetTask(ctx, owner, uuid.MustParse(task.ID))
	require.NoError(t, err)
	assert.Equal(t, project.ID, left.ProjectID)
	assert.Empty(t, left.SectionID)
}

func TestWebhookTaskLinkPersistence(t *testing.T) {
	ctx := context.Background()
	repo := tododb.New(testDB)
	s := services.NewTodosService(repo, time.Now)
	owner := uuid.NewString()
	otherOwner := uuid.NewString()
	cleanupOwner(t, owner, otherOwner)

	project, err := s.CreateProject(ctx, owner, noID(), "Ops", "")
	require.NoError(t, err)
	projectID := uuid.MustParse(project.ID)
	otherProject, err := s.CreateProject(ctx, otherOwner, noID(), "Theirs", "")
	require.NoError(t, err)
	otherProjectID := uuid.MustParse(otherProject.ID)

	hook, err := repo.CreateWebhook(ctx, owner, projectID, "Alertmanager")
	require.NoError(t, err)
	otherHook, err := repo.CreateWebhook(ctx, otherOwner, otherProjectID, "Theirs")
	require.NoError(t, err)

	var columns int
	require.NoError(t, testDB.QueryRow(ctx, `
		SELECT count(*) FROM information_schema.columns
		WHERE table_schema = 'todos' AND table_name = 'webhooks'
			AND column_name LIKE '%token%'`).Scan(&columns))
	assert.Zero(t, columns)

	hooks, err := s.ListWebhooks(ctx, owner, uuid.NullUUID{UUID: projectID, Valid: true})
	require.NoError(t, err)
	assert.Equal(t, []domain.Webhook{hook}, hooks)
	hooks, err = s.ListWebhooks(ctx, owner,
		uuid.NullUUID{UUID: otherProjectID, Valid: true})
	require.NoError(t, err)
	assert.Empty(t, hooks)

	title := "Disk full"
	created, _, wasCreated, err := s.IngestWebhook(
		ctx, owner, uuid.MustParse(hook.ID),
		domain.WebhookEnvelope{ExternalID: "ext-1", Title: &title},
	)
	require.NoError(t, err)
	assert.True(t, wasCreated)
	var webhookID, externalID string
	require.NoError(t, testDB.QueryRow(ctx, `
		SELECT webhook_id::text, external_id FROM todos.tasks WHERE id = $1`,
		created.ID).Scan(&webhookID, &externalID))
	assert.Equal(t, hook.ID, webhookID)
	assert.Equal(t, "ext-1", externalID)

	updated, err := s.UpdateTask(ctx, owner, uuid.MustParse(created.ID), domain.TaskInput{
		Title:     "Disk full again",
		ProjectID: uuid.NullUUID{UUID: projectID, Valid: true},
	})
	require.NoError(t, err)
	found, err := repo.FindWebhookTask(ctx, owner, uuid.MustParse(hook.ID), "ext-1")
	require.NoError(t, err)
	assert.Equal(t, updated.ID, found.ID)
	_, err = repo.FindWebhookTask(
		ctx, otherOwner, uuid.MustParse(hook.ID), "ext-1")
	require.ErrorIs(t, err, database.ErrResourceNotFound)
	_, err = repo.FindWebhookTask(
		ctx, otherOwner, uuid.MustParse(otherHook.ID), "ext-1")
	require.ErrorIs(t, err, database.ErrResourceNotFound)
}
