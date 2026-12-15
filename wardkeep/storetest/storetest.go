// Package storetest is the contract every store of the factory core keeps:
// wardkeep's SQLite store and the api's Postgres repositories run the same suite.
//
//nolint:exhaustruct,mnd,funlen,gochecknoglobals // fixtures set what a case needs
package storetest

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/services"
	"tools.xdoubleu.com/wardkeep/storage"
)

// Stores are the stores under test.
type Stores struct {
	Tasks     services.TaskStore
	Repos     services.RepoStore
	Settings  services.SettingsStore
	Runners   services.RunnerStore
	Jobs      services.JobStore
	Events    services.JobEventStore
	Linked    services.LinkedPullRequestStore
	Lingering services.LingeringPullRequestStore
	Routines  services.RoutineStore
	Chats     services.ChatStore
	CI        services.CIAgreementStore
}

// Fresh returns stores with no tasks and default settings. Repos left by
// earlier tests may remain: the suite makes its own, named uniquely.
type Fresh func(t *testing.T) Stores

var human = models.Actor{Kind: models.ActorHuman, ID: "u1", Browser: true, Admin: true}

const sentryURL = "https://sentry.io/issues/4242/"

// Run runs the contract against stores from fresh.
func Run(t *testing.T, fresh Fresh) {
	t.Helper()
	suites := map[string]func(*testing.T, Stores){
		"repos":    reposContract,
		"settings": settingsContract,
		"tasks":    tasksContract,
		"comments": commentsContract,
		"wait":     waitContract,
		"find":     findContract,
		"pickup":   pickupContract,
		"signals":  signalsContract,
		"refs":     refsContract,
		"runners":  runnersContract,
		"jobs":     jobsContract,
		"routines": routinesContract,
		"events":   eventsContract,
		"prs":      pullRequestsContract,
		"ci":       ciContract,
		"chats":    chatsContract,
	}
	for name, suite := range suites {
		t.Run(name, func(t *testing.T) {
			suite(t, fresh(t))
		})
	}
}

func newRepo(t *testing.T, s Stores) *models.Repo {
	t.Helper()
	repo, err := s.Repos.Create(context.Background(), models.Repo{
		Owner: "owner-" + uuid.NewString(), Name: "repo", DefaultBranch: "main",
		TimeLimitMinutes: 60,
	})
	require.NoError(t, err)
	return repo
}

func newTask(
	t *testing.T,
	s Stores,
	repo *models.Repo,
	title string,
) *models.Task {
	t.Helper()
	task, err := s.Tasks.Create(context.Background(), models.Task{
		RepoID: repo.ID, Title: title, Body: "body of " + title,
		Priority: models.PriorityP2, Labels: []string{"a"},
	}, human)
	require.NoError(t, err)
	return task
}

func reposContract(t *testing.T, s Stores) {
	ctx := context.Background()
	repo, err := s.Repos.Create(ctx, models.Repo{
		Owner: "Acme-" + uuid.NewString(), Name: "Tools", DefaultBranch: "trunk",
		TimeLimitMinutes: 30, AutoPickup: true, RequireReview: true,
		SentryProjects: []string{"sp", "sp2"}, RedPRLabel: "red", RedPRBranchPrefix: "agent/",
	})
	require.NoError(t, err)
	assert.NotEqual(t, uuid.Nil, repo.ID)
	assert.Equal(t, "trunk", repo.DefaultBranch)
	assert.Equal(t, 30, repo.TimeLimitMinutes)
	assert.True(t, repo.AutoPickup)
	assert.True(t, repo.RequireReview)
	assert.Equal(t, []string{"sp", "sp2"}, repo.SentryProjects)
	assert.Equal(t, "red", repo.RedPRLabel)
	assert.Equal(t, "agent/", repo.RedPRBranchPrefix)
	assert.WithinDuration(t, time.Now(), repo.CreatedAt, time.Minute)

	got, err := s.Repos.Get(ctx, repo.ID)
	require.NoError(t, err)
	assert.Equal(t, repo.Owner, got.Owner)

	t.Run("owner and name are unique ignoring case", func(t *testing.T) {
		_, err = s.Repos.Create(ctx, models.Repo{
			Owner: "ACME-" + repo.Owner[len("Acme-"):], Name: "tools",
			DefaultBranch: "main", TimeLimitMinutes: 60,
		})
		require.ErrorIs(t, err, storage.ErrConflict)
	})

	t.Run("update replaces every field", func(t *testing.T) {
		edit := *repo
		edit.DefaultBranch, edit.AutoPickup, edit.RequireReview = "dev", false, false
		edit.TimeLimitMinutes, edit.SentryProjects = 45, []string{"other"}
		updated, updErr := s.Repos.Update(ctx, edit)
		require.NoError(t, updErr)
		assert.Equal(t, "dev", updated.DefaultBranch)
		assert.False(t, updated.AutoPickup)
		assert.False(t, updated.RequireReview)
		assert.Equal(t, 45, updated.TimeLimitMinutes)
		assert.Equal(t, []string{"other"}, updated.SentryProjects)
		assert.Equal(t, repo.ID, updated.ID)
		assert.False(t, updated.UpdatedAt.Before(repo.UpdatedAt))
	})

	t.Run("unknown repo is not found", func(t *testing.T) {
		_, err = s.Repos.Get(ctx, uuid.New())
		require.ErrorIs(t, err, storage.ErrNotFound)
		_, err = s.Repos.Update(ctx, models.Repo{
			ID: uuid.New(), Owner: "x", Name: "y", TimeLimitMinutes: 60,
		})
		require.ErrorIs(t, err, storage.ErrNotFound)
	})

	t.Run("alert secret hash is stored and survives an update", func(t *testing.T) {
		hashed, hashErr := s.Repos.SetAlertSecretHash(ctx, repo.ID, "abc123")
		require.NoError(t, hashErr)
		assert.Equal(t, "abc123", hashed.AlertSecretHash)
		edit := *hashed
		edit.AlertSecretHash = ""
		kept, updErr := s.Repos.Update(ctx, edit)
		require.NoError(t, updErr)
		assert.Equal(t, "abc123", kept.AlertSecretHash)
		_, hashErr = s.Repos.SetAlertSecretHash(ctx, uuid.New(), "x")
		require.ErrorIs(t, hashErr, storage.ErrNotFound)
	})

	t.Run("list is ordered by owner and name", func(t *testing.T) {
		other, createErr := s.Repos.Create(ctx, models.Repo{
			Owner: repo.Owner, Name: "Aaa", TimeLimitMinutes: 60,
		})
		require.NoError(t, createErr)
		list, listErr := s.Repos.List(ctx)
		require.NoError(t, listErr)
		var ids []uuid.UUID
		for _, r := range list {
			ids = append(ids, r.ID)
		}
		assert.Contains(t, ids, repo.ID)
		assert.Less(t, indexOf(ids, other.ID), indexOf(ids, repo.ID))
	})

	t.Run("archive hides the repo and winds down its work", func(t *testing.T) {
		gone := newRepo(t, s)
		task := newTask(t, s, gone, "kept")
		job := newJob(t, s, gone, task)
		_, saveErr := s.Routines.Save(ctx, models.Routine{
			Name: "wind-down-" + uuid.NewString()[:8], RepoID: gone.ID,
			Enabled: true, IntervalMinutes: 30, UpdatedBy: creator,
		})
		require.NoError(t, saveErr)

		archived, archErr := s.Repos.Archive(ctx, gone.ID)
		require.NoError(t, archErr)
		require.NotNil(t, archived.ArchivedAt)
		assert.True(t, archived.Archived())

		again, archErr := s.Repos.Archive(ctx, gone.ID)
		require.NoError(t, archErr)
		assert.True(t, archived.ArchivedAt.Equal(*again.ArchivedAt))

		list, listErr := s.Repos.List(ctx)
		require.NoError(t, listErr)
		for _, r := range list {
			assert.NotEqual(t, gone.ID, r.ID)
		}
		hidden, getErr := s.Repos.Get(ctx, gone.ID)
		require.NoError(t, getErr)
		assert.True(t, hidden.Archived())
		_, updErr := s.Repos.Update(ctx, *gone)
		require.ErrorIs(t, updErr, storage.ErrNotFound)

		kept, taskErr := s.Tasks.Get(ctx, task.ID)
		require.NoError(t, taskErr)
		assert.Equal(t, gone.ID, kept.RepoID)
		cancelled, jobErr := s.Jobs.Get(ctx, job.ID)
		require.NoError(t, jobErr)
		assert.Equal(t, models.JobCancelled, cancelled.Status)
		routines, routErr := s.Routines.List(ctx)
		require.NoError(t, routErr)
		for _, r := range routines {
			if r.RepoID == gone.ID {
				assert.False(t, r.Enabled)
			}
		}

		_, err = s.Repos.Archive(ctx, uuid.New())
		require.ErrorIs(t, err, storage.ErrNotFound)
	})
}

func indexOf(ids []uuid.UUID, id uuid.UUID) int {
	for i, v := range ids {
		if v == id {
			return i
		}
	}
	return -1
}

func settingsContract(t *testing.T, s Stores) {
	ctx := context.Background()
	paused, err := s.Settings.PickupPaused(ctx)
	require.NoError(t, err)
	assert.False(t, paused)
	digest, err := s.Settings.ImageDigest(ctx)
	require.NoError(t, err)
	assert.Empty(t, digest)
	done, err := s.Settings.PathRulesBackfilled(ctx)
	require.NoError(t, err)
	assert.False(t, done)

	require.NoError(t, s.Settings.SetPickupPaused(ctx, true))
	require.NoError(t, s.Settings.SetImageDigest(ctx, "sha256:abc"))
	require.NoError(t, s.Settings.SetPathRulesBackfilled(ctx))

	paused, _ = s.Settings.PickupPaused(ctx)
	digest, _ = s.Settings.ImageDigest(ctx)
	done, _ = s.Settings.PathRulesBackfilled(ctx)
	assert.True(t, paused)
	assert.Equal(t, "sha256:abc", digest)
	assert.True(t, done, "one switch leaves the others alone")

	require.NoError(t, s.Settings.SetPickupPaused(ctx, false))
	paused, _ = s.Settings.PickupPaused(ctx)
	digest, _ = s.Settings.ImageDigest(ctx)
	assert.False(t, paused)
	assert.Equal(t, "sha256:abc", digest)
}

func tasksContract(t *testing.T, s Stores) {
	ctx := context.Background()
	repo := newRepo(t, s)

	first := newTask(t, s, repo, "first")
	second := newTask(t, s, repo, "second")

	t.Run("create starts in backlog and numbers tasks", func(t *testing.T) {
		assert.Equal(t, models.StatusBacklog, first.Status)
		assert.Positive(t, first.Number)
		assert.Greater(t, second.Number, first.Number)
		assert.Equal(t, repo.ID, first.RepoID)
		assert.Equal(t, "body of first", first.Body)
		assert.Equal(t, models.PriorityP2, first.Priority)
		assert.Equal(t, []string{"a"}, first.Labels)
		assert.Equal(t, "human:u1", first.CreatedBy)
		assert.False(t, first.PickupApproved)
		assert.Empty(t, first.PickupBlocked)
		assert.Nil(t, first.Wait)
		assert.WithinDuration(t, time.Now(), first.CreatedAt, time.Minute)

		got, err := s.Tasks.Get(ctx, first.ID)
		require.NoError(t, err)
		assert.Equal(t, first.ID, got.ID)
		assert.Equal(t, first.Number, got.Number)
		assert.Equal(t, first.Title, got.Title)
		assert.True(t, first.CreatedAt.Equal(got.CreatedAt))
	})

	t.Run("create in ready approves the text", func(t *testing.T) {
		ready, err := s.Tasks.Create(ctx, models.Task{
			RepoID: repo.ID, Title: "r", Priority: models.PriorityP1,
			Status: models.StatusReady, Labels: []string{},
		}, human)
		require.NoError(t, err)
		assert.Equal(t, models.StatusReady, ready.Status)
		assert.True(t, ready.PickupApproved)
		assert.Empty(t, ready.Labels)
	})

	t.Run("create for an unknown repo is not found", func(t *testing.T) {
		_, err := s.Tasks.Create(ctx, models.Task{
			RepoID: uuid.New(), Title: "x", Priority: models.PriorityP2,
			Labels: []string{},
		}, human)
		require.ErrorIs(t, err, storage.ErrNotFound)
	})

	t.Run("unknown task is not found", func(t *testing.T) {
		_, err := s.Tasks.Get(ctx, uuid.New())
		require.ErrorIs(t, err, storage.ErrNotFound)
		_, err = s.Tasks.Move(ctx, uuid.New(), models.StatusDone)
		require.ErrorIs(t, err, storage.ErrNotFound)
		_, err = s.Tasks.Update(ctx, models.Task{
			ID: uuid.New(), Title: "x", Priority: models.PriorityP2,
		}, human)
		require.ErrorIs(t, err, storage.ErrNotFound)
		_, err = s.Tasks.BlockPickup(ctx, uuid.New(), "why")
		require.ErrorIs(t, err, storage.ErrNotFound)
		_, _, err = s.Tasks.Pin(ctx, uuid.New())
		require.ErrorIs(t, err, storage.ErrNotFound)
	})

	t.Run("update replaces title, body, priority and labels", func(t *testing.T) {
		task := newTask(t, s, repo, "to edit")
		edit := *task
		edit.Title, edit.Body = "edited", "new body"
		edit.Priority, edit.Labels = models.PriorityP0, []string{"x", "y"}
		updated, err := s.Tasks.Update(ctx, edit, human)
		require.NoError(t, err)
		assert.Equal(t, "edited", updated.Title)
		assert.Equal(t, "new body", updated.Body)
		assert.Equal(t, models.PriorityP0, updated.Priority)
		assert.Equal(t, []string{"x", "y"}, updated.Labels)
		assert.Equal(t, task.Number, updated.Number)
		assert.Equal(t, models.StatusBacklog, updated.Status)
	})

	t.Run("move changes the column", func(t *testing.T) {
		task := newTask(t, s, repo, "to move")
		moved, err := s.Tasks.Move(ctx, task.ID, models.StatusReady)
		require.NoError(t, err)
		assert.Equal(t, models.StatusReady, moved.Status)
		assert.True(t, moved.PickupApproved)

		moved, err = s.Tasks.Move(ctx, task.ID, models.StatusInReview)
		require.NoError(t, err)
		assert.Equal(t, models.StatusInReview, moved.Status)
		assert.False(t, moved.PickupApproved, "leaving Ready drops the approved text")
	})

	t.Run("move to backlog or ready clears the pickup block", func(t *testing.T) {
		task := newTask(t, s, repo, "blocked")
		blocked, err := s.Tasks.BlockPickup(ctx, task.ID, "why")
		require.NoError(t, err)
		assert.Equal(t, "why", blocked.PickupBlocked)
		moved, err := s.Tasks.Move(ctx, task.ID, models.StatusInProgress)
		require.NoError(t, err)
		assert.Equal(t, "why", moved.PickupBlocked)
		moved, err = s.Tasks.Move(ctx, task.ID, models.StatusBacklog)
		require.NoError(t, err)
		assert.Empty(t, moved.PickupBlocked)
	})

	t.Run("labels, merge commit and the merged check", func(t *testing.T) {
		task := newTask(t, s, repo, "merged")
		require.NoError(t, s.Tasks.SetLabels(ctx, task.ID, []string{"p", "q"}))
		require.NoError(t, s.Tasks.SetMergeSHA(ctx, task.ID, "abc123"))
		got, err := s.Tasks.Get(ctx, task.ID)
		require.NoError(t, err)
		assert.Equal(t, []string{"p", "q"}, got.Labels)
		assert.Equal(t, "abc123", got.MergeSHA)

		merged, err := s.Tasks.AllMerged(ctx, []int64{task.Number})
		require.NoError(t, err)
		assert.True(t, merged, "a merge commit counts")

		open := newTask(t, s, repo, "unmerged")
		merged, err = s.Tasks.AllMerged(ctx, []int64{task.Number, open.Number})
		require.NoError(t, err)
		assert.False(t, merged)
		_, err = s.Tasks.Move(ctx, open.ID, models.StatusTesting)
		require.NoError(t, err)
		merged, err = s.Tasks.AllMerged(ctx, []int64{task.Number, open.Number})
		require.NoError(t, err)
		assert.True(t, merged, "Testing counts")

		merged, err = s.Tasks.AllMerged(ctx, []int64{task.Number, 1 << 40})
		require.NoError(t, err)
		assert.False(t, merged, "a missing task does not")
		merged, err = s.Tasks.AllMerged(ctx, nil)
		require.NoError(t, err)
		assert.False(t, merged)

		_, err = s.Tasks.Move(ctx, task.ID, models.StatusDone)
		require.NoError(t, err)
		list, err := s.Tasks.MergedBetween(ctx, time.Now().Add(-time.Hour),
			time.Now().Add(time.Hour))
		require.NoError(t, err)
		var found *models.Task
		for i := range list {
			if list[i].ID == task.ID {
				found = &list[i]
			}
		}
		require.NotNil(t, found)
		assert.Equal(t, "abc123", found.MergeSHA)
		assert.Equal(t, models.StatusDone, found.Status)
		assert.Equal(t, repo.ID, found.RepoID)
		list, err = s.Tasks.MergedBetween(ctx, time.Now().Add(-3*time.Hour),
			time.Now().Add(-2*time.Hour))
		require.NoError(t, err)
		for _, x := range list {
			assert.NotEqual(t, task.ID, x.ID)
		}
	})

	t.Run("reporter is told once, when the task is done", func(t *testing.T) {
		task := newTask(t, s, repo, "reported")
		require.NoError(t, s.Tasks.SetReporter(ctx, task.ID, "user-9"))
		_, ok, err := s.Tasks.ClaimReporterNotice(ctx, task.ID)
		require.NoError(t, err)
		assert.False(t, ok, "not Done yet")

		_, err = s.Tasks.Move(ctx, task.ID, models.StatusDone)
		require.NoError(t, err)
		who, ok, err := s.Tasks.ClaimReporterNotice(ctx, task.ID)
		require.NoError(t, err)
		assert.True(t, ok)
		assert.Equal(t, "user-9", who)
		_, ok, err = s.Tasks.ClaimReporterNotice(ctx, task.ID)
		require.NoError(t, err)
		assert.False(t, ok, "already told")

		plain := newTask(t, s, repo, "unreported")
		_, err = s.Tasks.Move(ctx, plain.ID, models.StatusDone)
		require.NoError(t, err)
		_, ok, err = s.Tasks.ClaimReporterNotice(ctx, plain.ID)
		require.NoError(t, err)
		assert.False(t, ok, "no reporter")
	})

	t.Run("an unpinned task has no runner", func(t *testing.T) {
		runner, branch, err := s.Tasks.Pin(ctx, second.ID)
		require.NoError(t, err)
		assert.Equal(t, uuid.Nil, runner)
		assert.Empty(t, branch)
	})
}

func commentsContract(t *testing.T, s Stores) {
	ctx := context.Background()
	repo := newRepo(t, s)
	task := newTask(t, s, repo, "commented")

	c1, err := s.Tasks.AddComment(ctx, task.ID, "human:u1", "one")
	require.NoError(t, err)
	c2, err := s.Tasks.AddComment(ctx, task.ID, "agent:a", "two")
	require.NoError(t, err)
	assert.NotEqual(t, uuid.Nil, c1.ID)
	assert.Equal(t, task.ID, c1.TaskID)
	assert.Equal(t, "agent:a", c2.Author)

	list, err := s.Tasks.Comments(ctx, task.ID)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, []string{chatOne, chatTwo}, []string{list[0].Body, list[1].Body})

	got, err := s.Tasks.Get(ctx, task.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, got.CommentCount)
	assert.False(t, got.UpdatedAt.Before(task.UpdatedAt))

	_, err = s.Tasks.AddComment(ctx, uuid.New(), "human:u1", "lost")
	require.ErrorIs(t, err, storage.ErrNotFound)

	none, err := s.Tasks.Comments(ctx, uuid.New())
	require.NoError(t, err)
	assert.Empty(t, none)
}

func waitContract(t *testing.T, s Stores) {
	ctx := context.Background()
	repo := newRepo(t, s)
	task := newTask(t, s, repo, "waits")
	review := time.Now().Add(time.Hour).Truncate(time.Second)
	parked := time.Now().Add(-time.Hour).Truncate(time.Second)

	require.NoError(t, s.Tasks.SetWait(ctx, task.ID, models.WaitParams{
		Kind: models.WaitTasks, TaskNumbers: []int64{3, 4}, Text: "on others",
		ReviewAt: &review,
	}, human))
	got, err := s.Tasks.Get(ctx, task.ID)
	require.NoError(t, err)
	require.NotNil(t, got.Wait, "a task in any status shows its wait")

	moved, err := s.Tasks.Move(ctx, task.ID, models.StatusReady)
	require.NoError(t, err)
	require.NotNil(t, moved.Wait)
	assert.Equal(t, models.WaitTasks, moved.Wait.Kind)
	assert.Equal(t, []int64{3, 4}, moved.Wait.TaskNumbers)
	assert.Equal(t, "on others", moved.Wait.Text)
	assert.Equal(t, "human:u1", moved.Wait.SetBy)
	require.NotNil(t, moved.Wait.ReviewAt)
	assert.True(t, review.Equal(*moved.Wait.ReviewAt))
	assert.Nil(t, moved.Wait.ParkedAt)

	require.NoError(t, s.Tasks.SetWait(ctx, task.ID, models.WaitParams{
		Kind: models.WaitPullRequest, Text: "pr", PRURL: "https://x/pull/1",
		Branch: "agent/t1", HeadSHA: "deadbeef", ResumeCount: 2, ParkedAt: &parked,
	}, human))
	got, err = s.Tasks.Get(ctx, task.ID)
	require.NoError(t, err)
	require.NotNil(t, got.Wait)
	assert.Equal(t, models.WaitPullRequest, got.Wait.Kind)
	assert.Empty(t, got.Wait.TaskNumbers)
	assert.Nil(t, got.Wait.ReviewAt)
	assert.Equal(t, "https://x/pull/1", got.Wait.PRURL)
	assert.Equal(t, "agent/t1", got.Wait.Branch)
	assert.Equal(t, "deadbeef", got.Wait.HeadSHA)
	assert.Equal(t, 2, got.Wait.ResumeCount)
	require.NotNil(t, got.Wait.ParkedAt)
	assert.True(t, parked.Equal(*got.Wait.ParkedAt))

	listed, err := s.Tasks.ByKeys(ctx, []uuid.UUID{task.ID}, nil)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	require.NotNil(t, listed[0].Wait)

	moved, err = s.Tasks.Move(ctx, task.ID, models.StatusInReview)
	require.NoError(t, err)
	require.NotNil(t, moved.Wait, "a move keeps the wait")
	assert.Equal(t, models.WaitPullRequest, moved.Wait.Kind)

	require.NoError(t, s.Tasks.ClearWait(ctx, task.ID))
	got, err = s.Tasks.Get(ctx, task.ID)
	require.NoError(t, err)
	assert.Nil(t, got.Wait)
	assert.Equal(t, models.StatusInReview, got.Status)
	require.NoError(t, s.Tasks.ClearWait(ctx, task.ID), "no wait is a no-op")

	require.Error(t, s.Tasks.SetWait(ctx, uuid.New(), models.WaitParams{
		Kind: models.WaitOwner, Text: "x",
	}, human))
}

func findContract(t *testing.T, s Stores) {
	ctx := context.Background()
	repo := newRepo(t, s)
	other := newRepo(t, s)
	tag := uuid.NewString()

	mk := func(r *models.Repo, title string, labels ...string) *models.Task {
		task, err := s.Tasks.Create(ctx, models.Task{
			RepoID: r.ID, Title: title, Body: "Needle " + tag,
			Priority: models.PriorityP2, Labels: append([]string{}, labels...),
		}, human)
		require.NoError(t, err)
		return task
	}
	a := mk(repo, "alpha "+tag, "Bug")
	b := mk(repo, "beta", "feature")
	c := mk(other, "gamma")
	_, err := s.Tasks.Move(ctx, b.ID, models.StatusDone)
	require.NoError(t, err)

	ids := func(f models.TaskFilter) []uuid.UUID {
		list, findErr := s.Tasks.Find(ctx, f)
		require.NoError(t, findErr)
		out := make([]uuid.UUID, 0, len(list))
		for _, x := range list {
			assert.Empty(t, x.Body, "listed tasks carry no body")
			out = append(out, x.ID)
		}
		return out
	}

	assert.ElementsMatch(t, []uuid.UUID{a.ID, b.ID, c.ID},
		ids(models.TaskFilter{Query: "needle " + tag}), "title or body, any case")
	assert.ElementsMatch(t, []uuid.UUID{a.ID}, ids(models.TaskFilter{
		Query: "ALPHA " + tag}))
	assert.ElementsMatch(t, []uuid.UUID{a.ID, b.ID},
		ids(models.TaskFilter{Query: tag, RepoID: &repo.ID}))
	assert.ElementsMatch(t, []uuid.UUID{b.ID},
		ids(models.TaskFilter{Query: tag, Status: models.StatusDone}))
	assert.ElementsMatch(t, []uuid.UUID{a.ID},
		ids(models.TaskFilter{Query: tag, Label: "bug"}))
	assert.Empty(t, ids(models.TaskFilter{Query: tag, Label: "nope"}))

	list, err := s.Tasks.List(ctx, tag)
	require.NoError(t, err)
	assert.Len(t, list, 3)

	byKeys, err := s.Tasks.ByKeys(ctx, []uuid.UUID{a.ID}, []int64{c.Number})
	require.NoError(t, err)
	got := []uuid.UUID{}
	for _, x := range byKeys {
		got = append(got, x.ID)
		assert.NotEmpty(t, x.Body)
	}
	assert.ElementsMatch(t, []uuid.UUID{a.ID, c.ID}, got)
	empty, err := s.Tasks.ByKeys(ctx, nil, nil)
	require.NoError(t, err)
	assert.Empty(t, empty)

	statuses, err := s.Tasks.Statuses(ctx, []uuid.UUID{a.ID, b.ID, uuid.New()})
	require.NoError(t, err)
	assert.Equal(t, map[uuid.UUID]models.Status{
		a.ID: models.StatusBacklog, b.ID: models.StatusDone,
	}, statuses)
	statuses, err = s.Tasks.Statuses(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, statuses)
}

func pickupContract(t *testing.T, s Stores) {
	ctx := context.Background()
	repo := newRepo(t, s)

	ready, err := s.Tasks.Create(ctx, models.Task{
		RepoID: repo.ID, Title: "go", Priority: models.PriorityP2,
		Status: models.StatusReady, Labels: []string{},
	}, human)
	require.NoError(t, err)

	require.NoError(t, s.Tasks.NoteAutoPickupOff(ctx))
	require.NoError(t, s.Tasks.NoteAutoPickupOff(ctx))

	got, err := s.Tasks.Get(ctx, ready.ID)
	require.NoError(t, err)
	assert.Contains(t, got.PickupBlocked, "Skipped by auto pickup: ")
	assert.Contains(t, got.PickupBlocked, repo.Owner+"/repo")
	comments, err := s.Tasks.Comments(ctx, ready.ID)
	require.NoError(t, err)
	require.Len(t, comments, 1, "noted once")
	assert.Equal(t, "system:auto-pickup", comments[0].Author)
	assert.Contains(t, comments[0].Body, "Not picked up")

	backlog := newTask(t, s, repo, "not ready")
	require.NoError(t, s.Tasks.NoteAutoPickupOff(ctx))
	comments, err = s.Tasks.Comments(ctx, backlog.ID)
	require.NoError(t, err)
	assert.Empty(t, comments)
}

func signalsContract(t *testing.T, s Stores) {
	ctx := context.Background()
	repo := newRepo(t, s)
	task, err := s.Tasks.Create(ctx, models.Task{
		RepoID: repo.ID, Title: "fix " + sentryURL,
		Priority: models.PriorityP2, Labels: []string{},
	}, human)
	require.NoError(t, err)
	seen, err := s.Tasks.Get(ctx, task.ID)
	require.NoError(t, err)
	require.Len(t, seen.Signals, 1)
	assert.Equal(t, "sentry", seen.Signals[0].Source)
	assert.Equal(t, "4242", seen.Signals[0].ExternalID)
	assert.Equal(t, models.SignalOpen, seen.Signals[0].State)

	const alert = "https://github.com/o/r/security/dependabot/7"
	_, err = s.Tasks.AddComment(ctx, task.ID, "human:u1", "also "+alert)
	require.NoError(t, err)
	got, err := s.Tasks.Get(ctx, task.ID)
	require.NoError(t, err)
	require.Len(t, got.Signals, 2)
	assert.Equal(t, "dependabot", got.Signals[0].Source, "ordered by source")
	assert.Equal(t, "o/r#7", got.Signals[0].ExternalID)

	edit := *got
	edit.Body = "again " + sentryURL
	updated, err := s.Tasks.Update(ctx, edit, human)
	require.NoError(t, err)
	assert.Len(t, updated.Signals, 2, "a re-seen mention adds nothing")

	list, err := s.Tasks.Find(ctx, models.TaskFilter{Signal: "SENTRY:4242"})
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, task.ID, list[0].ID)
	assert.Len(t, list[0].Signals, 2)
	for _, filter := range []string{"sentry", "4242", "o/r#7", "dependabot#o/r#7"} {
		list, err = s.Tasks.Find(ctx, models.TaskFilter{Signal: filter})
		require.NoError(t, err)
		assert.NotEmpty(t, list, filter)
	}
	list, err = s.Tasks.Find(ctx, models.TaskFilter{Signal: "sentry:999999"})
	require.NoError(t, err)
	assert.Empty(t, list)
}

func refsContract(t *testing.T, s Stores) {
	ctx := context.Background()
	repo := newRepo(t, s)
	task := newTask(t, s, repo, "ref")

	for _, ref := range []string{models.TaskRef(task.Number), "t" +
		itoa(task.Number), itoa(task.Number), task.ID.String()} {
		id, err := s.Tasks.Resolve(ctx, ref)
		require.NoError(t, err, ref)
		assert.Equal(t, task.ID, id, ref)
	}

	_, err := s.Tasks.Resolve(ctx, "not a task")
	require.ErrorIs(t, err, models.ErrInvalidTaskRef)
	_, err = s.Tasks.Resolve(ctx, "T-999999999")
	require.ErrorIs(t, err, storage.ErrNotFound)
}

func itoa(n int64) string {
	return models.TaskRef(n)[len("T-"):]
}
