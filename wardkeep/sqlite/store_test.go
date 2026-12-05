//nolint:exhaustruct // fixtures set only the fields a case needs
package sqlite_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/sqlite"
	"tools.xdoubleu.com/wardkeep/storage"
	"tools.xdoubleu.com/wardkeep/storetest"
)

func open(t *testing.T, path string) *sqlite.Store {
	t.Helper()
	s, err := sqlite.Open(context.Background(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestStoreContract(t *testing.T) {
	storetest.Run(t, func(t *testing.T) storetest.Stores {
		s := open(t, ":memory:")
		return storetest.Stores{Tasks: s.Tasks, Repos: s.Repos, Settings: s.Settings}
	})
}

func TestTasksPersistAcrossReopening(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "board.db")
	actor := models.Actor{Kind: models.ActorHuman, ID: "u1"}

	first, err := sqlite.Open(ctx, path)
	require.NoError(t, err)
	repo, err := first.Repos.Create(ctx, models.Repo{
		Owner: "o", Name: "n", TimeLimitMinutes: 60,
	})
	require.NoError(t, err)
	task, err := first.Tasks.Create(ctx, models.Task{
		RepoID: repo.ID, Title: "kept", Priority: models.PriorityP1,
		Labels: []string{"l"},
	}, actor)
	require.NoError(t, err)
	require.NoError(t, first.Settings.SetImageDigest(ctx, "d"))
	require.NoError(t, first.Close())

	second := open(t, path)
	got, err := second.Tasks.Get(ctx, task.ID)
	require.NoError(t, err)
	assert.Equal(t, "kept", got.Title)
	assert.Equal(t, task.Number, got.Number)
	assert.Equal(t, []string{"l"}, got.Labels)
	digest, err := second.Settings.ImageDigest(ctx)
	require.NoError(t, err)
	assert.Equal(t, "d", digest)

	next, err := second.Tasks.Create(ctx, models.Task{
		RepoID: repo.ID, Title: "next", Priority: models.PriorityP2,
	}, actor)
	require.NoError(t, err)
	assert.Greater(t, next.Number, task.Number)
}

func TestOpenFailsOnAnUnusablePath(t *testing.T) {
	_, err := sqlite.Open(context.Background(),
		filepath.Join(t.TempDir(), "missing", "board.db"))
	require.Error(t, err)
}

func TestMoveLeavesTheReadyGuardToTheService(t *testing.T) {
	ctx := context.Background()
	s := open(t, ":memory:")
	repo, err := s.Repos.Create(ctx, models.Repo{
		Owner: "o", Name: "n", TimeLimitMinutes: 60,
	})
	require.NoError(t, err)
	task, err := s.Tasks.Create(ctx, models.Task{
		RepoID: repo.ID, Title: "t", Priority: models.PriorityP2,
	}, models.Actor{Kind: models.ActorHuman, ID: "u"})
	require.NoError(t, err)
	moved, err := s.Tasks.Move(ctx, task.ID, models.StatusReady)
	require.NoError(t, err)
	assert.Equal(t, models.StatusReady, moved.Status)
}

func TestNextReadyPicksByPriorityThenAge(t *testing.T) {
	ctx := context.Background()
	s := open(t, ":memory:")
	actor := models.Actor{Kind: models.ActorHuman, ID: "u"}
	off, err := s.Repos.Create(ctx, models.Repo{
		Owner: "o", Name: "off", TimeLimitMinutes: 60,
	})
	require.NoError(t, err)
	on, err := s.Repos.Create(ctx, models.Repo{
		Owner: "o", Name: "on", TimeLimitMinutes: 60, AutoPickup: true,
	})
	require.NoError(t, err)

	_, err = s.Tasks.NextReady(ctx)
	require.ErrorIs(t, err, storage.ErrNotFound)

	mk := func(repoID uuid.UUID, title string, p models.Priority) *models.Task {
		task, createErr := s.Tasks.Create(ctx, models.Task{
			RepoID: repoID, Title: title, Body: title + " body", Priority: p,
			Status: models.StatusReady,
		}, actor)
		require.NoError(t, createErr)
		return task
	}
	mk(off.ID, "off", models.PriorityP0)
	low := mk(on.ID, "low", models.PriorityP2)
	oldHigh := mk(on.ID, "old high", models.PriorityP1)
	mk(on.ID, "new high", models.PriorityP1)

	got, err := s.Tasks.NextReady(ctx)
	require.NoError(t, err)
	assert.Equal(t, oldHigh.ID, got.TaskID)
	assert.Equal(t, oldHigh.Number, got.Number)
	assert.Equal(t, on.ID, got.RepoID)
	assert.Equal(t, "old high", got.Title)
	assert.Equal(t, "old high body", got.Body)

	t.Run("a skip block is cleared, another is kept", func(t *testing.T) {
		_, err = s.Tasks.BlockPickup(ctx, oldHigh.ID, "Skipped by auto pickup: x")
		require.NoError(t, err)
		got, err = s.Tasks.NextReady(ctx)
		require.NoError(t, err)
		assert.Equal(t, oldHigh.ID, got.TaskID)
		task, getErr := s.Tasks.Get(ctx, oldHigh.ID)
		require.NoError(t, getErr)
		assert.Empty(t, task.PickupBlocked)

		_, err = s.Tasks.BlockPickup(ctx, oldHigh.ID, "bad repo settings")
		require.NoError(t, err)
		got, err = s.Tasks.NextReady(ctx)
		require.NoError(t, err)
		assert.NotEqual(t, oldHigh.ID, got.TaskID)
		assert.NotEqual(t, low.ID, got.TaskID)
	})

	t.Run("a paused board picks nothing", func(t *testing.T) {
		require.NoError(t, s.Settings.SetPickupPaused(ctx, true))
		_, err = s.Tasks.NextReady(ctx)
		require.ErrorIs(t, err, storage.ErrNotFound)
	})
}

func TestRunnerPin(t *testing.T) {
	ctx := context.Background()
	s := open(t, ":memory:")
	repo, err := s.Repos.Create(ctx, models.Repo{
		Owner: "o", Name: "n", TimeLimitMinutes: 60,
	})
	require.NoError(t, err)
	task, err := s.Tasks.Create(ctx, models.Task{
		RepoID: repo.ID, Title: "t", Priority: models.PriorityP2,
	}, models.Actor{Kind: models.ActorHuman, ID: "u"})
	require.NoError(t, err)

	runner := uuid.New()
	require.NoError(t, s.Tasks.SetRunner(ctx, task.ID, runner, "agent/t1"))
	id, branch, err := s.Tasks.Pin(ctx, task.ID)
	require.NoError(t, err)
	assert.Equal(t, runner, id)
	assert.Equal(t, "agent/t1", branch)
}
