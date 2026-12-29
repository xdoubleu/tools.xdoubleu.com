//nolint:exhaustruct // test envelopes set only the fields under test
package services_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	tododb "tools.xdoubleu.com/apps/todos/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/todos/api/internal/services"
	"tools.xdoubleu.com/kit/api/database"
)

func webhookTitle(s string) *string { return &s }

//nolint:funlen,maintidx // one flow covers webhook rules and ingestion
func TestWebhooksRulesAndIngest(t *testing.T) {
	ctx := context.Background()
	s := services.NewTodosService(tododb.New(testDB), time.Now)
	owner := uuid.NewString()
	otherOwner := uuid.NewString()
	t.Cleanup(func() {
		for _, table := range []string{
			"comments", "sections", "tasks", "webhooks", "projects", "labels",
		} {
			_, err := testDB.Exec(ctx,
				"DELETE FROM todos."+table+" WHERE owner_user_id = ANY($1::text[])",
				[]string{owner, otherOwner})
			require.NoError(t, err)
		}
	})

	project, err := s.CreateProject(ctx, owner, noID(), "Ops", "")
	require.NoError(t, err)
	projectID := uuid.MustParse(project.ID)
	section, err := s.CreateSection(ctx, owner, noID(), projectID, "Todo", 0)
	require.NoError(t, err)
	otherProject, err := s.CreateProject(ctx, otherOwner, noID(), "Theirs", "")
	require.NoError(t, err)
	otherProjectID := uuid.MustParse(otherProject.ID)

	_, _, err = s.CreateWebhook(ctx, owner, noID(), projectID, " ")
	require.ErrorIs(t, err, services.ErrInvalid)
	_, _, err = s.CreateWebhook(ctx, owner, noID(), projectID, strings.Repeat("x", 101))
	require.ErrorIs(t, err, services.ErrInvalid)
	_, _, err = s.CreateWebhook(ctx, owner, noID(), uuid.Nil, "x")
	require.ErrorIs(t, err, services.ErrInvalid)
	_, _, err = s.CreateWebhook(ctx, owner, noID(), uuid.New(), "x")
	require.ErrorIs(t, err, database.ErrResourceNotFound)

	hook, token, err := s.CreateWebhook(ctx, owner, noID(), projectID, " Alertmanager ")
	require.NoError(t, err)
	assert.Equal(t, "Alertmanager", hook.Name)
	assert.Equal(t, project.ID, hook.ProjectID)
	assert.Regexp(t, regexp.MustCompile(`^[0-9a-f]{64}$`), token)
	var storedHash string
	require.NoError(t, testDB.QueryRow(ctx,
		"SELECT token_hash FROM todos.webhooks WHERE id = $1", hook.ID).
		Scan(&storedHash))
	sum := sha256.Sum256([]byte(token))
	assert.Equal(t, hex.EncodeToString(sum[:]), storedHash)
	assert.NotEqual(t, token, storedHash)

	hooks, err := s.ListWebhooks(ctx, owner, uuid.NullUUID{UUID: uuid.Nil, Valid: false})
	require.NoError(t, err)
	assert.Equal(t, []domain.Webhook{hook}, hooks)
	hooks, err = s.ListWebhooks(ctx, owner,
		uuid.NullUUID{UUID: projectID, Valid: true})
	require.NoError(t, err)
	assert.Equal(t, []domain.Webhook{hook}, hooks)
	hooks, err = s.ListWebhooks(ctx, owner,
		uuid.NullUUID{UUID: otherProjectID, Valid: true})
	require.NoError(t, err)
	assert.Empty(t, hooks)

	_, err = s.UpdateWebhook(ctx, owner, uuid.MustParse(hook.ID), "")
	require.ErrorIs(t, err, services.ErrInvalid)
	renamed, err := s.UpdateWebhook(ctx, owner, uuid.MustParse(hook.ID), "Alerts")
	require.NoError(t, err)
	assert.Equal(t, "Alerts", renamed.Name)
	hook = renamed

	otherHook, otherToken, err := s.CreateWebhook(
		ctx, otherOwner, noID(), otherProjectID, "Theirs",
	)
	require.NoError(t, err)
	for _, op := range []func() error{
		func() error {
			_, opErr := s.UpdateWebhook(
				ctx, owner, uuid.MustParse(otherHook.ID), "x",
			)
			return opErr
		},
		func() error {
			_, _, opErr := s.RotateWebhook(
				ctx, owner, uuid.MustParse(otherHook.ID),
			)
			return opErr
		},
		func() error {
			return s.DeleteWebhook(ctx, owner, uuid.MustParse(otherHook.ID))
		},
	} {
		require.ErrorIs(t, op(), database.ErrResourceNotFound)
	}

	rotated, newToken, err := s.RotateWebhook(ctx, owner, uuid.MustParse(hook.ID))
	require.NoError(t, err)
	assert.Equal(t, hook.ID, rotated.ID)
	assert.NotEqual(t, token, newToken)
	hook = rotated
	token = newToken

	_, _, _, err = s.IngestWebhook(
		ctx, uuid.MustParse(hook.ID), "wrong", domain.WebhookEnvelope{},
	)
	require.ErrorIs(t, err, services.ErrUnauthorized)
	_, _, _, err = s.IngestWebhook(
		ctx, uuid.MustParse(hook.ID), "", domain.WebhookEnvelope{},
	)
	require.ErrorIs(t, err, services.ErrUnauthorized)
	_, _, _, err = s.IngestWebhook(
		ctx, uuid.New(), token, domain.WebhookEnvelope{Title: webhookTitle("x")},
	)
	require.ErrorIs(t, err, services.ErrUnauthorized)

	_, _, _, err = s.IngestWebhook(
		ctx, uuid.MustParse(hook.ID), token,
		domain.WebhookEnvelope{ExternalID: "ext-1"},
	)
	require.ErrorIs(t, err, services.ErrInvalid)
	_, _, _, err = s.IngestWebhook(
		ctx, uuid.MustParse(hook.ID), token, domain.WebhookEnvelope{},
	)
	require.ErrorIs(t, err, services.ErrInvalid)

	labels := []string{"critical"}
	sectionName := "todo"
	priority := 3
	comment := "firing"
	created, added, wasCreated, err := s.IngestWebhook(
		ctx, uuid.MustParse(hook.ID), token, domain.WebhookEnvelope{
			ExternalID: "ext-1",
			Title:      webhookTitle("Disk full"),
			Section:    &sectionName,
			Labels:     &labels,
			Priority:   &priority,
			Comment:    &comment,
		},
	)
	require.NoError(t, err)
	assert.True(t, wasCreated)
	assert.Equal(t, "Disk full", created.Title)
	assert.Equal(t, section.ID, created.SectionID)
	assert.Equal(t, 3, created.Priority)
	assert.Len(t, created.LabelIDs, 1)
	require.NotNil(t, added)
	assert.Equal(t, hook.Name, added.Author)
	assert.Equal(t, "firing", added.Body)

	// A normal task update preserves the webhook link.
	updated, err := s.UpdateTask(
		ctx, owner, uuid.MustParse(created.ID),
		domain.TaskInput{ //nolint:exhaustruct //only title and links matter
			Title:     "Disk full again",
			ProjectID: uuid.NullUUID{UUID: projectID, Valid: true},
			SectionID: uuid.NullUUID{UUID: uuid.MustParse(section.ID), Valid: true},
		},
	)
	require.NoError(t, err)
	var webhookID, externalID string
	require.NoError(t, testDB.QueryRow(ctx, `
		SELECT webhook_id::text, external_id FROM todos.tasks WHERE id = $1`,
		created.ID).Scan(&webhookID, &externalID))
	assert.Equal(t, hook.ID, webhookID)
	assert.Equal(t, "ext-1", externalID)
	repo := tododb.New(testDB)
	found, err := repo.FindWebhookTask(
		ctx, owner, uuid.MustParse(hook.ID), "ext-1",
	)
	require.NoError(t, err)
	assert.Equal(t, updated.ID, found.ID)
	_, err = repo.FindWebhookTask(
		ctx, otherOwner, uuid.MustParse(hook.ID), "ext-1",
	)
	require.ErrorIs(t, err, database.ErrResourceNotFound)

	// Same externalId updates the task and adds a comment without duplicating.
	updatedTitle := "Disk full again"
	commentOnly := "still firing"
	second, secondComment, secondCreated, err := s.IngestWebhook(
		ctx, uuid.MustParse(hook.ID), token, domain.WebhookEnvelope{
			ExternalID: "ext-1",
			Title:      &updatedTitle,
			Comment:    &commentOnly,
		},
	)
	require.NoError(t, err)
	assert.False(t, secondCreated)
	assert.Equal(t, created.ID, second.ID)
	assert.Equal(t, "Disk full again", second.Title)
	assert.Equal(t, section.ID, second.SectionID)
	require.NotNil(t, secondComment)
	assert.Equal(t, hook.Name, secondComment.Author)
	taskList, err := s.ListTasks(ctx, owner, domain.TaskFilter{
		View: domain.ViewOpen, ProjectID: uuid.NullUUID{}, LabelID: uuid.NullUUID{},
		Today: time.Time{},
	})
	require.NoError(t, err)
	require.Len(t, taskList, 1)

	// A comment-only delivery leaves the task as it was.
	onlyComment := "resolved"
	same, commentAdded, _, err := s.IngestWebhook(
		ctx, uuid.MustParse(hook.ID), token, domain.WebhookEnvelope{
			ExternalID: "ext-1", Comment: &onlyComment,
		},
	)
	require.NoError(t, err)
	assert.Equal(t, second, same)
	require.NotNil(t, commentAdded)
	assert.Equal(t, "resolved", commentAdded.Body)

	// The other owner's hook has its own task namespace.
	theirTitle := "theirs"
	theirTask, _, theirCreated, err := s.IngestWebhook(
		ctx, uuid.MustParse(otherHook.ID), otherToken,
		domain.WebhookEnvelope{ExternalID: "ext-1", Title: &theirTitle},
	)
	require.NoError(t, err)
	assert.True(t, theirCreated)
	assert.Equal(t, otherProject.ID, theirTask.ProjectID)
	assert.NotEqual(t, created.ID, theirTask.ID)
	untouched, err := s.GetTask(ctx, owner, uuid.MustParse(created.ID))
	require.NoError(t, err)
	assert.Equal(t, "Disk full again", untouched.Title)

	// Empty externalId always creates a new task.
	for range 2 {
		title := "repeat"
		task, comment, made, opErr := s.IngestWebhook(
			ctx, uuid.MustParse(hook.ID), token,
			domain.WebhookEnvelope{Title: &title},
		)
		require.NoError(t, opErr)
		assert.True(t, made)
		assert.Nil(t, comment)
		assert.NotEqual(t, created.ID, task.ID)
	}

	require.NoError(t, s.DeleteWebhook(ctx, owner, uuid.MustParse(hook.ID)))
	_, _, _, err = s.IngestWebhook(
		ctx, uuid.MustParse(hook.ID), token,
		domain.WebhookEnvelope{Title: webhookTitle("x")},
	)
	require.ErrorIs(t, err, services.ErrUnauthorized)
}
