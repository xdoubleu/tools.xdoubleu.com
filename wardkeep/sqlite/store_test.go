//nolint:exhaustruct // fixtures set only the fields a case needs
package sqlite_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"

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
		return storetest.Stores{
			Tasks: s.Tasks, Repos: s.Repos, Settings: s.Settings,
			Runners: s.Runners, Jobs: s.Jobs, Events: s.Events, Linked: s.Linked,
			Lingering: s.Lingering, Routines: s.Routines, Chats: s.Chats, CI: s.CI,
		}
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

	onlineRunner(t, s)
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

func onlineRunner(t *testing.T, s *sqlite.Store) *models.Runner {
	t.Helper()
	ctx := context.Background()
	_, err := s.Runners.Create(ctx, "mac", "human:u", "code", time.Now().Add(time.Hour))
	require.NoError(t, err)
	runner, err := s.Runners.Pair(ctx, "code", "token", "v1")
	require.NoError(t, err)
	return runner
}

func TestSetJobsOffRecordsAndClearsTheReason(t *testing.T) {
	ctx := context.Background()
	s := open(t, ":memory:")
	runner := onlineRunner(t, s)

	require.NoError(t, s.Runners.SetJobsOff(ctx, runner.ID, "unsupported container"))
	got, err := s.Runners.ByToken(ctx, "token")
	require.NoError(t, err)
	assert.Equal(t, "unsupported container", got.JobsOff)

	require.NoError(t, s.Runners.SetJobsOff(ctx, runner.ID, ""))
	got, err = s.Runners.ByToken(ctx, "token")
	require.NoError(t, err)
	assert.Empty(t, got.JobsOff)
}

func TestNextReadyGating(t *testing.T) {
	ctx := context.Background()
	s := open(t, ":memory:")
	repo, err := s.Repos.Create(ctx, models.Repo{
		Owner: "o", Name: "n", TimeLimitMinutes: 60, AutoPickup: true,
	})
	require.NoError(t, err)
	actor := models.Actor{Kind: models.ActorHuman, ID: "u"}
	mk := func(title string, status models.Status) *models.Task {
		task, createErr := s.Tasks.Create(ctx, models.Task{
			RepoID: repo.ID, Title: title, Body: title, Priority: models.PriorityP2,
			Status: status,
		}, actor)
		require.NoError(t, createErr)
		return task
	}
	ready := mk("ready", models.StatusReady)

	t.Run("no online runner has no slot", func(t *testing.T) {
		_, err = s.Tasks.NextReady(ctx)
		require.ErrorIs(t, err, storage.ErrNotFound)
	})

	runner := onlineRunner(t, s)

	t.Run("a free slot picks", func(t *testing.T) {
		got, nextErr := s.Tasks.NextReady(ctx)
		require.NoError(t, nextErr)
		assert.Equal(t, ready.ID, got.TaskID)
	})

	t.Run("a queued job holds pickup", func(t *testing.T) {
		other := mk("other", models.StatusBacklog)
		_, err = s.Jobs.Create(ctx, models.Job{
			TaskID: other.ID, RepoID: repo.ID, Prompt: "p", Branch: "b",
			CreatedBy: "human:u",
		})
		require.NoError(t, err)
		_, err = s.Tasks.NextReady(ctx)
		require.ErrorIs(t, err, storage.ErrNotFound)

		_, err = s.Jobs.Claim(ctx, runner.ID, 1, models.HarnessOpenCode, "m", false)
		require.NoError(t, err)
		_, err = s.Tasks.NextReady(ctx)
		require.ErrorIs(t, err, storage.ErrNotFound, "the only slot is taken")

		require.NoError(t, s.Runners.SetMaxJobs(ctx, runner.ID, 2))
		_, err = s.Tasks.NextReady(ctx)
		require.NoError(t, err)
	})

	t.Run("a lingering pull request holds its repo until given up", func(t *testing.T) {
		stuck := models.LingeringPullRequest{
			URL: "https://github.com/o/n/pull/1", RepoID: repo.ID, Number: 1,
			Branch: "b", HeadSHA: "h", Lingering: true, Reason: "ci_failed",
		}
		require.NoError(t, s.Lingering.Replace(ctx, repo.ID,
			[]models.LingeringPullRequest{stuck}))
		_, err = s.Tasks.NextReady(ctx)
		require.ErrorIs(t, err, storage.ErrNotFound)

		require.NoError(t, s.Lingering.MarkFailed(ctx, stuck.URL, "h"))
		_, err = s.Tasks.NextReady(ctx)
		require.NoError(t, err)
	})
}

func TestStoresPersistAcrossReopening(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "board.db")
	first, err := sqlite.Open(ctx, path)
	require.NoError(t, err)
	repo, err := first.Repos.Create(ctx, models.Repo{
		Owner: "o", Name: "n", TimeLimitMinutes: 60,
	})
	require.NoError(t, err)
	_, err = first.Routines.Save(ctx, models.Routine{
		Name: "r", RepoID: repo.ID, Enabled: true, IntervalMinutes: 5,
	})
	require.NoError(t, err)
	require.NoError(t, first.Close())

	second := open(t, path)
	got, err := second.Routines.Get(ctx, "r")
	require.NoError(t, err)
	assert.Equal(t, 5, got.IntervalMinutes)
}

func TestRecentJobsAreNewestFirstWithinTheCutoff(t *testing.T) {
	ctx := context.Background()
	s := open(t, ":memory:")
	repo, err := s.Repos.Create(ctx, models.Repo{
		Owner: "o", Name: "n", TimeLimitMinutes: 60,
	})
	require.NoError(t, err)
	for _, name := range []string{"a", "b", "c"} {
		_, err = s.Jobs.Create(ctx, models.Job{
			RepoID: repo.ID, Routine: name, Status: models.JobQueued, Prompt: name,
		})
		require.NoError(t, err)
		time.Sleep(2 * time.Millisecond)
	}

	jobs, err := s.RecentJobs(ctx, time.Now().Add(-time.Hour), 2)
	require.NoError(t, err)
	require.Len(t, jobs, 2)
	assert.Equal(t, "c", jobs[0].Routine)
	assert.Equal(t, "b", jobs[1].Routine)

	jobs, err = s.RecentJobs(ctx, time.Now().Add(time.Hour), 10)
	require.NoError(t, err)
	assert.Empty(t, jobs)
}

func TestNextReadySkipsATaskWithAnOpenWait(t *testing.T) {
	ctx := context.Background()
	s := open(t, ":memory:")
	repo, err := s.Repos.Create(ctx, models.Repo{
		Owner: "o", Name: "n", TimeLimitMinutes: 60, AutoPickup: true,
	})
	require.NoError(t, err)
	actor := models.Actor{Kind: models.ActorHuman, ID: "u"}
	task, err := s.Tasks.Create(ctx, models.Task{
		RepoID: repo.ID, Title: "t", Body: "b", Priority: models.PriorityP2,
		Status: models.StatusReady,
	}, actor)
	require.NoError(t, err)
	onlineRunner(t, s)

	require.NoError(t, s.Tasks.SetWait(ctx, task.ID,
		models.WaitParams{Kind: models.WaitTasks, Text: "on T-1"}, actor))
	_, err = s.Tasks.NextReady(ctx)
	require.ErrorIs(t, err, storage.ErrNotFound)

	require.NoError(t, s.Tasks.ClearWait(ctx, task.ID))
	got, err := s.Tasks.NextReady(ctx)
	require.NoError(t, err)
	assert.Equal(t, task.ID, got.TaskID)
}

func TestWaitOverlayMigrationMapsLegacyWaitingRows(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "board.db")
	s := open(t, path)
	repo, err := s.Repos.Create(ctx, models.Repo{
		Owner: "o", Name: "n", TimeLimitMinutes: 60,
	})
	require.NoError(t, err)
	human := models.Actor{Kind: models.ActorHuman, ID: "u"}
	system := models.Actor{Kind: "system", ID: "waiting"}
	legacy := func(title string, w models.WaitParams, by models.Actor) uuid.UUID {
		task, createErr := s.Tasks.Create(ctx, models.Task{
			RepoID: repo.ID, Title: title, Priority: models.PriorityP2,
			Status: models.StatusWaiting,
		}, human)
		require.NoError(t, createErr)
		require.NoError(t, s.Tasks.SetWait(ctx, task.ID, w, by))
		return task.ID
	}
	pr := legacy("pr", models.WaitParams{Kind: models.WaitPullRequest, Text: "x"}, human)
	owner := legacy("owner", models.WaitParams{Kind: models.WaitOwner, Text: "x"}, human)
	session := legacy("session",
		models.WaitParams{Kind: models.WaitTasks, Text: "x"}, system)
	other := legacy("other", models.WaitParams{Kind: models.WaitDeploy, Text: "x"}, human)
	bare, err := s.Tasks.Create(ctx, models.Task{
		RepoID: repo.ID, Title: "bare", Priority: models.PriorityP2,
		Status: models.StatusWaiting,
	}, human)
	require.NoError(t, err)
	require.NoError(t, s.Close())

	// Forget the migration so reopening applies it to the legacy rows.
	raw, err := sql.Open("sqlite", "file:"+path)
	require.NoError(t, err)
	_, err = raw.ExecContext(ctx,
		`DELETE FROM schema_migrations WHERE name LIKE '%00006%'`)
	require.NoError(t, err)
	require.NoError(t, raw.Close())

	s = open(t, path)
	for id, want := range map[uuid.UUID]models.Status{
		pr: models.StatusInReview, owner: models.StatusNeedsYou,
		session: models.StatusInProgress, other: models.StatusReady,
		bare.ID: models.StatusWaiting,
	} {
		got, getErr := s.Tasks.Get(ctx, id)
		require.NoError(t, getErr)
		assert.Equal(t, want, got.Status, got.Title)
		if id != bare.ID {
			assert.NotNil(t, got.Wait, "%s keeps its wait", got.Title)
		}
	}
}
