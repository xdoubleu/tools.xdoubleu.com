//nolint:exhaustruct // test envelopes set only the fields under test
package services_test

import (
	"context"
	"errors"
	"strings"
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

func webhookTitle(s string) *string { return &s }

type fakeHookOAuth struct {
	authURL  string
	verifier string
	state    string
	codes    map[string]string
}

func newFakeHookOAuth() *fakeHookOAuth {
	return &fakeHookOAuth{
		authURL: "https://id.example/authorize",
		codes:   map[string]string{"good": "key-123"},
	}
}

func (f *fakeHookOAuth) AuthURL(state, verifier string) string {
	f.state, f.verifier = state, verifier
	return f.authURL + "?state=" + state
}

func (f *fakeHookOAuth) Exchange(
	_ context.Context, code, verifier string,
) (string, error) {
	if f.verifier != verifier {
		return "", errors.New("wrong verifier")
	}
	token, ok := f.codes[code]
	if !ok {
		return "", errors.New("bad code")
	}
	return token, nil
}

// makeHook starts and finishes a hook sign-in for the owner.
func makeHook(
	t *testing.T,
	s *services.TodosService,
	oauth *fakeHookOAuth,
	owner, projectID, name string,
) services.HookKey {
	t.Helper()
	url, err := s.StartWebhook(
		context.Background(), owner, uuid.MustParse(projectID), name,
	)
	require.NoError(t, err)
	state := strings.TrimPrefix(url, oauth.authURL+"?state=")
	require.NotEmpty(t, state)
	require.NotEmpty(t, oauth.verifier)
	made, err := s.FinishWebhook(context.Background(), state, "good", owner)
	require.NoError(t, err)
	return made
}

//nolint:funlen,maintidx // one flow covers webhook rules and ingestion
func TestWebhooksRulesAndIngest(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	s := services.NewTodosService(tododb.New(testDB), func() time.Time { return now })
	oauth := newFakeHookOAuth()
	s.SetHookOAuth(oauth)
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

	// Invalid input and projects that aren't the caller's never reach Pocket ID.
	_, err = s.StartWebhook(ctx, owner, projectID, " ")
	require.ErrorIs(t, err, services.ErrInvalid)
	_, err = s.StartWebhook(ctx, owner, projectID, strings.Repeat("x", 101))
	require.ErrorIs(t, err, services.ErrInvalid)
	_, err = s.StartWebhook(ctx, owner, uuid.Nil, "x")
	require.ErrorIs(t, err, services.ErrInvalid)
	_, err = s.StartWebhook(ctx, owner, uuid.New(), "x")
	require.ErrorIs(t, err, database.ErrResourceNotFound)
	_, err = s.StartWebhook(ctx, owner, otherProjectID, "x")
	require.ErrorIs(t, err, database.ErrResourceNotFound)
	noOAuth := services.NewTodosService(tododb.New(testDB), time.Now)
	_, err = noOAuth.StartWebhook(ctx, owner, projectID, "x")
	require.ErrorIs(t, err, services.ErrInvalid)

	hook := makeHook(t, s, oauth, owner, project.ID, " Alertmanager ")
	assert.Equal(t, "Alertmanager", hook.Hook.Name)
	assert.Equal(t, project.ID, hook.Hook.ProjectID)
	assert.Equal(t, "key-123", hook.Token)
	// The hook is stored without any token or hash.
	var columns int
	require.NoError(t, testDB.QueryRow(ctx, `
		SELECT count(*) FROM information_schema.columns
		WHERE table_schema = 'todos' AND table_name = 'webhooks'
			AND column_name LIKE '%token%'`).Scan(&columns))
	assert.Zero(t, columns)

	wantHook := hook.Hook
	hooks, err := s.ListWebhooks(ctx, owner, uuid.NullUUID{UUID: uuid.Nil, Valid: false})
	require.NoError(t, err)
	assert.Equal(t, []domain.Webhook{wantHook}, hooks)
	hooks, err = s.ListWebhooks(ctx, owner, uuid.NullUUID{UUID: projectID, Valid: true})
	require.NoError(t, err)
	assert.Equal(t, []domain.Webhook{wantHook}, hooks)
	hooks, err = s.ListWebhooks(ctx, owner,
		uuid.NullUUID{UUID: otherProjectID, Valid: true})
	require.NoError(t, err)
	assert.Empty(t, hooks)

	// An answer only counts for whoever started it, once and before it expires.
	url, err := s.StartWebhook(ctx, owner, projectID, "Alerts")
	require.NoError(t, err)
	state := strings.TrimPrefix(url, oauth.authURL+"?state=")
	_, err = s.FinishWebhook(ctx, state, "good", otherOwner)
	require.ErrorIs(t, err, services.ErrInvalid)
	_, err = s.FinishWebhook(ctx, state, "", owner)
	require.ErrorIs(t, err, services.ErrInvalid)
	_, err = s.FinishWebhook(ctx, state, "bad", owner)
	require.ErrorIs(t, err, services.ErrInvalid)
	_, err = s.FinishWebhook(ctx, state, "good", owner)
	require.ErrorIs(t, err, services.ErrInvalid, "a failed answer is used up")
	url, err = s.StartWebhook(ctx, owner, projectID, "Alerts")
	require.NoError(t, err)
	state = strings.TrimPrefix(url, oauth.authURL+"?state=")
	now = now.Add(11 * time.Minute)
	_, err = s.FinishWebhook(ctx, state, "good", owner)
	require.ErrorIs(t, err, services.ErrInvalid, "an old answer is refused")
	now = now.Add(-11 * time.Minute)

	_, err = s.UpdateWebhook(ctx, owner, uuid.MustParse(hook.Hook.ID), "")
	require.ErrorIs(t, err, services.ErrInvalid)
	renamed, err := s.UpdateWebhook(ctx, owner, uuid.MustParse(hook.Hook.ID), "Alerts")
	require.NoError(t, err)
	assert.Equal(t, "Alerts", renamed.Name)
	hook.Hook = renamed

	otherHook := makeHook(t, s, oauth, otherOwner, otherProject.ID, "Theirs")
	for _, op := range []func() error{
		func() error {
			_, opErr := s.UpdateWebhook(
				ctx, owner, uuid.MustParse(otherHook.Hook.ID), "x",
			)
			return opErr
		},
		func() error {
			return s.DeleteWebhook(ctx, owner, uuid.MustParse(otherHook.Hook.ID))
		},
		func() error {
			_, _, _, opErr := s.IngestWebhook(
				ctx, owner, uuid.MustParse(otherHook.Hook.ID),
				domain.WebhookEnvelope{Title: webhookTitle("x")},
			)
			return opErr
		},
	} {
		require.ErrorIs(t, op(), database.ErrResourceNotFound)
	}

	_, _, _, err = s.IngestWebhook(
		ctx, owner, uuid.New(), domain.WebhookEnvelope{Title: webhookTitle("x")},
	)
	require.ErrorIs(t, err, database.ErrResourceNotFound)
	_, _, _, err = s.IngestWebhook(
		ctx, otherOwner, uuid.MustParse(hook.Hook.ID),
		domain.WebhookEnvelope{Title: webhookTitle("x")},
	)
	require.ErrorIs(t, err, database.ErrResourceNotFound)

	_, _, _, err = s.IngestWebhook(
		ctx, owner, uuid.MustParse(hook.Hook.ID),
		domain.WebhookEnvelope{ExternalID: "ext-1"},
	)
	require.ErrorIs(t, err, services.ErrInvalid)
	_, _, _, err = s.IngestWebhook(
		ctx, owner, uuid.MustParse(hook.Hook.ID), domain.WebhookEnvelope{},
	)
	require.ErrorIs(t, err, services.ErrInvalid)

	labels := []string{"critical"}
	sectionName := "todo"
	priority := 3
	comment := "firing"
	created, added, wasCreated, err := s.IngestWebhook(
		ctx, owner, uuid.MustParse(hook.Hook.ID), domain.WebhookEnvelope{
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
	assert.Equal(t, hook.Hook.Name, added.Author)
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
	assert.Equal(t, hook.Hook.ID, webhookID)
	assert.Equal(t, "ext-1", externalID)
	repo := tododb.New(testDB)
	found, err := repo.FindWebhookTask(
		ctx, owner, uuid.MustParse(hook.Hook.ID), "ext-1",
	)
	require.NoError(t, err)
	assert.Equal(t, updated.ID, found.ID)
	_, err = repo.FindWebhookTask(
		ctx, otherOwner, uuid.MustParse(hook.Hook.ID), "ext-1",
	)
	require.ErrorIs(t, err, database.ErrResourceNotFound)

	// Same externalId updates the task and adds a comment without duplicating.
	updatedTitle := "Disk full again"
	commentOnly := "still firing"
	second, secondComment, secondCreated, err := s.IngestWebhook(
		ctx, owner, uuid.MustParse(hook.Hook.ID), domain.WebhookEnvelope{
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
	assert.Equal(t, hook.Hook.Name, secondComment.Author)
	taskList, err := s.ListTasks(ctx, owner, domain.TaskFilter{
		View: domain.ViewOpen, ProjectID: uuid.NullUUID{}, LabelID: uuid.NullUUID{},
		Today: time.Time{},
	})
	require.NoError(t, err)
	require.Len(t, taskList, 1)

	// A comment-only delivery leaves the task as it was.
	onlyComment := "resolved"
	same, commentAdded, _, err := s.IngestWebhook(
		ctx, owner, uuid.MustParse(hook.Hook.ID), domain.WebhookEnvelope{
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
		ctx, otherOwner, uuid.MustParse(otherHook.Hook.ID),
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
			ctx, owner, uuid.MustParse(hook.Hook.ID),
			domain.WebhookEnvelope{Title: &title},
		)
		require.NoError(t, opErr)
		assert.True(t, made)
		assert.Nil(t, comment)
		assert.NotEqual(t, created.ID, task.ID)
	}

	require.NoError(t, s.DeleteWebhook(ctx, owner, uuid.MustParse(hook.Hook.ID)))
	_, _, _, err = s.IngestWebhook(
		ctx, owner, uuid.MustParse(hook.Hook.ID),
		domain.WebhookEnvelope{Title: webhookTitle("x")},
	)
	require.ErrorIs(t, err, database.ErrResourceNotFound)
}
