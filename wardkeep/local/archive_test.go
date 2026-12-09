package local_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/local"
	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/services"
	"tools.xdoubleu.com/wardkeep/sqlite"
	"tools.xdoubleu.com/wardkeep/storage"
)

func TestArchivedRepoTakesNoWorkAndKeepsItsTasksReadOnly(t *testing.T) {
	ctx := t.Context()
	store, err := sqlite.Open(ctx, ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	svc := local.NewServices(store, nil)
	admin := models.Actor{
		Kind: models.ActorHuman, ID: "local", Browser: true, Admin: true, Via: "",
	}

	repo, err := svc.Repos.Create(ctx, admin, services.RepoInput{
		Owner: "acme", Name: "widgets", DefaultBranch: "main",
		TimeLimitMinutes: 30, AutoPickup: true, RequireReview: false,
		SentryProject: "", RedPRLabel: "", RedPRBranchPrefix: "",
	})
	require.NoError(t, err)
	task, err := svc.Tasks.Create(ctx, admin, repo.ID, services.TaskInput{
		Title: "Write docs", Body: "Plain text", Priority: models.PriorityP2,
		Status: models.StatusReady, Labels: nil,
	})
	require.NoError(t, err)

	code := uuid.NewString()
	_, err = store.Runners.Create(ctx, "mac", "t", code, time.Now().Add(time.Hour))
	require.NoError(t, err)
	runner, err := store.Runners.Pair(ctx, code, "token-"+code, "v1")
	require.NoError(t, err)
	require.NoError(t, store.Runners.Touch(ctx, runner.ID, "v1", nil, false))

	picked, err := store.Tasks.NextReady(ctx)
	require.NoError(t, err, "an active repo's Ready task is picked up")
	assert.Equal(t, task.ID, picked.TaskID)

	script := models.Actor{
		Kind: models.ActorAgent, ID: "a", Browser: false, Admin: false, Via: "",
	}
	_, err = svc.Repos.Archive(ctx, script, repo.ID)
	require.Error(t, err, "only the board's own page removes a repo")

	_, err = svc.Repos.Archive(ctx, admin, repo.ID)
	require.NoError(t, err)

	_, err = store.Tasks.NextReady(ctx)
	require.ErrorIs(t, err, storage.ErrNotFound, "nothing is picked up for it")
	list, err := svc.Repos.List(ctx)
	require.NoError(t, err)
	assert.Empty(t, list)

	got, _, err := svc.Tasks.Get(ctx, task.ID)
	require.NoError(t, err)
	assert.Equal(t, task.Title, got.Title, "its tasks stay readable")

	_, err = svc.Tasks.Create(ctx, admin, repo.ID, services.TaskInput{
		Title: "More", Body: "x", Priority: models.PriorityP2,
		Status: "", Labels: nil,
	})
	require.ErrorContains(t, err, "removed from the board")
	_, err = svc.Tasks.Update(ctx, admin, task.ID, services.TaskInput{
		Title: "Edited", Body: "x", Priority: models.PriorityP2,
		Status: "", Labels: nil,
	})
	require.ErrorContains(t, err, "removed from the board")
	_, err = svc.Tasks.Move(ctx, admin, task.ID, models.StatusBacklog)
	require.ErrorContains(t, err, "removed from the board")
	_, err = svc.Jobs.Run(ctx, admin, task.ID)
	require.ErrorContains(t, err, "removed from the board")
	_, err = svc.Jobs.SaveRoutine(ctx, admin, services.RoutineInput{
		Name: "sweep", RepoID: repo.ID, Enabled: true, IntervalMinutes: 30,
	})
	require.ErrorContains(t, err, "removed from the board")
}
