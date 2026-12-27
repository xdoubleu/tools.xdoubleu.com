//nolint:exhaustruct,mnd,funlen // fixtures set what a case needs
package storetest

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database"
)

const creator = "human:u1"

// pairedRunner pairs a runner that is online.
func pairedRunner(t *testing.T, s Stores) *domain.Runner {
	t.Helper()
	ctx := context.Background()
	code := uuid.NewString()
	_, err := s.Runners.Create(ctx, "mac", creator, code, time.Now().Add(time.Hour))
	require.NoError(t, err)
	runner, err := s.Runners.Pair(ctx, code, "token-"+code, "v1")
	require.NoError(t, err)
	return runner
}

func runnersContract(t *testing.T, s Stores) {
	ctx := context.Background()

	t.Run("an expired code stops holding the active slot", func(t *testing.T) {
		_, err := s.Runners.Create(ctx, "old", creator, "expired",
			time.Now().Add(-time.Minute))
		require.NoError(t, err)
		_, err = s.Runners.Pair(ctx, "expired", "tok-expired", "v")
		require.ErrorIs(t, err, database.ErrResourceNotFound, "an expired code does not pair")
	})

	code := uuid.NewString()
	created, err := s.Runners.Create(ctx, "mac", creator, code,
		time.Now().Add(time.Hour))
	require.NoError(t, err)
	assert.Equal(t, "mac", created.Name)
	assert.Equal(t, creator, created.CreatedBy)
	require.NotNil(t, created.PairingExpiresAt)
	assert.Nil(t, created.PairedAt)

	t.Run("a second active runner conflicts", func(t *testing.T) {
		_, err = s.Runners.Create(ctx, "other", creator, "other-code",
			time.Now().Add(time.Hour))
		require.ErrorIs(t, err, database.ErrResourceConflict)
	})

	t.Run("a code works once", func(t *testing.T) {
		_, err = s.Runners.Pair(ctx, "unknown", "tok", "v1")
		require.ErrorIs(t, err, database.ErrResourceNotFound)

		paired, pairErr := s.Runners.Pair(ctx, code, "tok-"+code, "v1")
		require.NoError(t, pairErr)
		assert.Equal(t, created.ID, paired.ID)
		assert.NotNil(t, paired.PairedAt)
		assert.NotNil(t, paired.LastSeen)
		assert.Nil(t, paired.PairingExpiresAt)
		assert.Equal(t, "v1", paired.Version)

		_, err = s.Runners.Pair(ctx, code, "tok-again", "v1")
		require.ErrorIs(t, err, database.ErrResourceNotFound)
	})

	t.Run("a token finds its active runner", func(t *testing.T) {
		got, byErr := s.Runners.ByToken(ctx, "tok-"+code)
		require.NoError(t, byErr)
		assert.Equal(t, created.ID, got.ID)
		_, err = s.Runners.ByToken(ctx, "nope")
		require.ErrorIs(t, err, database.ErrResourceNotFound)
	})

	t.Run("touch keeps the version unless one is given", func(t *testing.T) {
		require.NoError(t, s.Runners.Touch(ctx, created.ID, ""))
		require.NoError(t, s.Runners.SetMaxJobs(ctx, created.ID, 3))
		list, listErr := s.Runners.List(ctx)
		require.NoError(t, listErr)
		require.NotEmpty(t, list)
		assert.Equal(t, "v1", list[0].Version)

		require.NoError(t, s.Runners.Touch(ctx, created.ID, "v2"))
		list, listErr = s.Runners.List(ctx)
		require.NoError(t, listErr)
		assert.Equal(t, "v2", list[0].Version)
		assert.True(t, list[0].Online(time.Now()))

		err = s.Runners.Touch(ctx, uuid.New(), "v")
		require.ErrorIs(t, err, database.ErrResourceNotFound)
	})

	t.Run("revoking keeps the first revoke time", func(t *testing.T) {
		first, revErr := s.Runners.Revoke(ctx, created.ID)
		require.NoError(t, revErr)
		require.NotNil(t, first.RevokedAt)
		again, revErr := s.Runners.Revoke(ctx, created.ID)
		require.NoError(t, revErr)
		assert.True(t, first.RevokedAt.Equal(*again.RevokedAt))

		_, err = s.Runners.ByToken(ctx, "tok-"+code)
		require.ErrorIs(t, err, database.ErrResourceNotFound)
		err = s.Runners.Touch(ctx, created.ID, "v")
		require.ErrorIs(t, err, database.ErrResourceNotFound)
		_, err = s.Runners.Revoke(ctx, uuid.New())
		require.ErrorIs(t, err, database.ErrResourceNotFound)
	})
}

func newJob(t *testing.T, s Stores, repo *domain.Repo, task *domain.Task) *domain.Job {
	t.Helper()
	job, err := s.Jobs.Create(context.Background(), domain.Job{
		TaskID: task.ID, RepoID: repo.ID, Prompt: "do it",
		Branch: "agent/t" + itoa(task.Number), CreatedBy: creator,
	})
	require.NoError(t, err)
	return job
}

func jobsContract(t *testing.T, s Stores) {
	ctx := context.Background()
	repo := newRepo(t, s)
	task := newTask(t, s, repo, "job")
	runner := pairedRunner(t, s)

	job := newJob(t, s, repo, task)
	assert.Equal(t, domain.JobQueued, job.Status)
	assert.Equal(t, task.ID, job.TaskID)
	assert.Equal(t, repo.ID, job.RepoID)
	assert.Equal(t, task.Number, job.TaskNumber)
	assert.Empty(t, job.Harness)
	assert.Nil(t, job.StartedAt)

	t.Run("a task has one unfinished job", func(t *testing.T) {
		_, err := s.Jobs.Create(ctx, domain.Job{
			TaskID: task.ID, RepoID: repo.ID, Prompt: "again", CreatedBy: creator,
		})
		require.ErrorIs(t, err, database.ErrResourceConflict)
	})

	t.Run("queue reads", func(t *testing.T) {
		got, err := s.Jobs.Get(ctx, job.ID)
		require.NoError(t, err)
		assert.Equal(t, "do it", got.Prompt)
		_, err = s.Jobs.Get(ctx, uuid.New())
		require.ErrorIs(t, err, database.ErrResourceNotFound)

		oldest, err := s.Jobs.OldestQueued(ctx)
		require.NoError(t, err)
		assert.Equal(t, job.ID, oldest.ID)
		n, err := s.Jobs.CountQueued(ctx)
		require.NoError(t, err)
		assert.Equal(t, 1, n)
		active, err := s.Jobs.Active(ctx)
		require.NoError(t, err)
		require.Len(t, active, 1)
		assert.Equal(t, job.ID, active[0].ID)
		running, err := s.Jobs.AnyRunning(ctx)
		require.NoError(t, err)
		assert.False(t, running)
		byTask, err := s.Jobs.ByTask(ctx, task.ID)
		require.NoError(t, err)
		require.Len(t, byTask, 1)
	})

	t.Run("claim", func(t *testing.T) {
		_, err := s.Jobs.Claim(ctx, runner.ID, 1, domain.HarnessClaudeCode, "", true)
		require.ErrorIs(t, err, database.ErrResourceNotFound, "a Claude Code runner skips")

		claimed, err := s.Jobs.Claim(ctx, runner.ID, 1, domain.HarnessOpenCode, "m", false)
		require.NoError(t, err)
		assert.Equal(t, job.ID, claimed.ID)
		assert.Equal(t, domain.JobRunning, claimed.Status)
		assert.Equal(t, domain.HarnessOpenCode, claimed.Harness)
		assert.Equal(t, "m", claimed.Model)
		require.NotNil(t, claimed.RunnerID)
		assert.Equal(t, runner.ID, *claimed.RunnerID)
		assert.NotNil(t, claimed.StartedAt)

		other := newTask(t, s, repo, "second")
		second := newJob(t, s, repo, other)
		_, err = s.Jobs.Claim(ctx, runner.ID, 1, domain.HarnessOpenCode, "m", false)
		require.ErrorIs(t, err, database.ErrResourceNotFound, "at its job cap")
		again, err := s.Jobs.Claim(ctx, runner.ID, 2, domain.HarnessOpenCode, "m", false)
		require.NoError(t, err)
		assert.Equal(t, second.ID, again.ID)

		ids, err := s.Jobs.Running(ctx, []uuid.UUID{job.ID, second.ID, uuid.New()})
		require.NoError(t, err)
		assert.ElementsMatch(t, []uuid.UUID{job.ID, second.ID}, ids)
		by, err := s.Jobs.StartedBy(ctx, []uuid.UUID{job.ID, uuid.New()})
		require.NoError(t, err)
		assert.Equal(t, map[uuid.UUID]string{job.ID: job.CreatedBy}, by)
		ids, err = s.Jobs.Running(ctx, nil)
		require.NoError(t, err)
		assert.Empty(t, ids)
		running, err := s.Jobs.AnyRunning(ctx)
		require.NoError(t, err)
		assert.True(t, running)
	})

	t.Run("check in and complete", func(t *testing.T) {
		nudge, err := s.Jobs.CheckIn(ctx, job.ID, "session-1")
		require.NoError(t, err)
		assert.Empty(t, nudge)

		queued, err := s.Jobs.SetNudge(ctx, job.ID, "fix it", "sig-1")
		require.NoError(t, err)
		assert.True(t, queued)
		queued, err = s.Jobs.SetNudge(ctx, job.ID, "fix it", "sig-1")
		require.NoError(t, err)
		assert.False(t, queued, "the same signature is not queued twice")
		nudge, err = s.Jobs.CheckIn(ctx, job.ID, "")
		require.NoError(t, err)
		assert.Equal(t, "fix it", nudge)
		nudge, err = s.Jobs.CheckIn(ctx, job.ID, "")
		require.NoError(t, err)
		assert.Empty(t, nudge, "a nudge is delivered once")
		queued, err = s.Jobs.SetNudge(ctx, job.ID, "again", "sig-1")
		require.NoError(t, err)
		assert.False(t, queued, "a delivered signature is not queued again")
		queued, err = s.Jobs.SetNudge(ctx, job.ID, "next", "sig-2")
		require.NoError(t, err)
		assert.True(t, queued)
		queued, err = s.Jobs.SetNudge(ctx, uuid.New(), "x", "sig-3")
		require.NoError(t, err)
		assert.False(t, queued, "no such running job")
		_, err = s.Jobs.CheckIn(ctx, uuid.New(), "")
		require.ErrorIs(t, err, database.ErrResourceNotFound)

		_, err = s.Jobs.Complete(ctx, job.ID, domain.JobSucceeded, "done", "",
			"https://github.com/o/r/pull/1", uuid.New(), false, nil)
		require.ErrorIs(t, err, database.ErrResourceNotFound, "another runner's job")

		resets := time.Now().Add(2 * time.Hour).Truncate(time.Microsecond)
		done, err := s.Jobs.Complete(ctx, job.ID, domain.JobSucceeded, "done", "",
			"https://github.com/o/r/pull/1", runner.ID, true, &resets)
		require.NoError(t, err)
		assert.Equal(t, domain.JobSucceeded, done.Status)
		assert.Equal(t, "done", done.Outcome)
		assert.Equal(t, "session-1", done.SessionID, "an empty session keeps the last")
		assert.Equal(t, "https://github.com/o/r/pull/1", done.PRURL)
		assert.True(t, done.Limited)
		require.NotNil(t, done.LimitResetsAt)
		assert.True(t, resets.Equal(*done.LimitResetsAt))
		assert.NotNil(t, done.FinishedAt)

		_, err = s.Jobs.CheckIn(ctx, job.ID, "")
		require.ErrorIs(t, err, database.ErrResourceNotFound)
		_, err = s.Jobs.Complete(ctx, job.ID, domain.JobFailed, "", "", "",
			runner.ID, false, nil)
		require.ErrorIs(t, err, database.ErrResourceNotFound, "already over")

		until, err := s.Jobs.ActiveLimit(ctx)
		require.NoError(t, err)
		require.NotNil(t, until)
		assert.True(t, resets.Equal(*until))
	})

	jobResultsContract(t, s, repo, task, job, runner)
	jobEndingsContract(t, s, repo, runner)
}

// jobResultsContract reads back what a completed job left.
func jobResultsContract(
	t *testing.T, s Stores, repo *domain.Repo, task *domain.Task, job *domain.Job,
	runner *domain.Runner,
) {
	ctx := context.Background()
	t.Run("pull request status", func(t *testing.T) {
		require.NoError(t, s.Jobs.MarkPullRequestPolled(ctx, job.ID))
		open, err := s.Jobs.WithOpenPullRequest(ctx, 10)
		require.NoError(t, err)
		require.Len(t, open, 1)
		assert.Equal(t, job.ID, open[0].ID)

		require.NoError(t,
			s.Jobs.SetPullRequestStatus(ctx, job.ID, "open", "passing", "approved"))
		got, err := s.Jobs.Get(ctx, job.ID)
		require.NoError(t, err)
		assert.Equal(t, "open", got.PRState)
		assert.Equal(t, "passing", got.PRCI)
		assert.Equal(t, "approved", got.PRReview)

		forTask, err := s.Tasks.Get(ctx, task.ID)
		require.NoError(t, err)
		assert.Equal(t, "https://github.com/o/r/pull/1", forTask.PRURL)
		assert.Equal(t, "open", forTask.PRState)
		assert.Equal(t, "passing", forTask.PRCI)
		assert.Equal(t, "approved", forTask.PRReview)

		with, err := s.Jobs.WithPullRequest(ctx, []uuid.UUID{task.ID, uuid.New()})
		require.NoError(t, err)
		assert.Equal(t, map[uuid.UUID]bool{task.ID: true}, with)
		with, err = s.Jobs.WithPullRequest(ctx, nil)
		require.NoError(t, err)
		assert.Empty(t, with)

		require.NoError(t, s.Jobs.SetPullRequestStatus(ctx, job.ID, "merged", "", ""))
		open, err = s.Jobs.WithOpenPullRequest(ctx, 10)
		require.NoError(t, err)
		assert.Empty(t, open)
	})

	t.Run("timings and the finisher are recorded once", func(t *testing.T) {
		timings := domain.JobTimings{
			Agent: 10, Gates: 4, Publish: 2, CI: 30, Merge: 1, Total: 50,
			GateRetries: 1, PushRetries: 2, CIRetries: 3,
		}
		require.NoError(t, s.Jobs.RecordTimings(ctx, job.ID, runner.ID, timings))
		require.ErrorIs(t, s.Jobs.RecordTimings(ctx, job.ID, runner.ID, timings),
			database.ErrResourceNotFound)
		require.ErrorIs(t, s.Jobs.RecordTimings(ctx, job.ID, uuid.New(), timings),
			database.ErrResourceNotFound)

		require.NoError(t, s.Jobs.RecordFinishedBy(ctx, job.ID, runner.ID,
			domain.HarnessClaudeCode, "fallback"))
		got, err := s.Jobs.Get(ctx, job.ID)
		require.NoError(t, err)
		assert.Equal(t, domain.HarnessClaudeCode, got.FinishedHarness)
		assert.Equal(t, "fallback", got.FinishedModel)
		require.ErrorIs(t, s.Jobs.RecordFinishedBy(ctx, uuid.New(), runner.ID,
			domain.HarnessClaudeCode, ""), database.ErrResourceNotFound)

		stats, err := s.Jobs.Stats(ctx, time.Now().Add(-time.Hour))
		require.NoError(t, err)
		byPhase := map[string]domain.PhaseStat{}
		for _, p := range stats.Phases {
			byPhase[p.Phase] = p
		}
		assert.InDelta(t, 50, byPhase["total"].Median, 0.001)
		assert.InDelta(t, 30, byPhase["ci"].P90, 0.001)
		assert.Equal(t, 1, byPhase["agent"].Jobs)
		require.Len(t, stats.Days, 1)
		assert.GreaterOrEqual(t, stats.Days[0].Jobs, 1)
		assert.Equal(t, 1, stats.Days[0].FirstGreen)
		assert.InDelta(t, 50, stats.Days[0].MedianTotal, 0.001)
		assert.Empty(t, stats.Red)

		empty, err := s.Jobs.Stats(ctx, time.Now().Add(time.Hour))
		require.NoError(t, err)
		assert.Empty(t, empty.Phases)
	})

	t.Run("succeeded jobs of a repo", func(t *testing.T) {
		got, err := s.Jobs.SucceededSince(ctx, repo.ID, time.Now().Add(-time.Hour))
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, job.ID, got[0].ID)
		got, err = s.Jobs.SucceededSince(ctx, repo.ID, time.Now().Add(time.Hour))
		require.NoError(t, err)
		assert.Empty(t, got)
	})
}

// jobEndingsContract covers the ways a job ends without success.
func jobEndingsContract(
	t *testing.T, s Stores, repo *domain.Repo, runner *domain.Runner,
) {
	ctx := context.Background()
	t.Run("cancel, lose and expire", func(t *testing.T) {
		queued := newTask(t, s, repo, "to cancel")
		newJob(t, s, repo, queued)
		cancelled, err := s.Jobs.CancelForTask(ctx, queued.ID)
		require.NoError(t, err)
		assert.Equal(t, domain.JobCancelled, cancelled.Status)
		assert.Equal(t, "Stopped from the board.", cancelled.Outcome)
		_, err = s.Jobs.CancelForTask(ctx, queued.ID)
		require.ErrorIs(t, err, database.ErrResourceNotFound)

		lostTask := newTask(t, s, repo, "to lose")
		lostJob := newJob(t, s, repo, lostTask)
		_, err = s.Jobs.Claim(ctx, runner.ID, 9, domain.HarnessOpenCode, "m", false)
		require.NoError(t, err)
		lost, err := s.Jobs.ExpireLost(ctx, time.Now().Add(-time.Hour))
		require.NoError(t, err)
		for _, j := range lost {
			assert.NotEqual(t, lostJob.ID, j.ID, "it checked in recently")
		}
		lost, err = s.Jobs.ExpireLost(ctx, time.Now().Add(time.Hour))
		require.NoError(t, err)
		ids := make([]uuid.UUID, len(lost))
		for i, j := range lost {
			ids[i] = j.ID
			assert.Equal(t, domain.JobLost, j.Status)
		}
		assert.Contains(t, ids, lostJob.ID)

		failed, err := s.Jobs.FailedSince(ctx, time.Now().Add(-time.Hour), 50)
		require.NoError(t, err)
		failedIDs := make([]uuid.UUID, len(failed))
		for i, j := range failed {
			failedIDs[i] = j.ID
			assert.Contains(t, []domain.JobStatus{domain.JobFailed, domain.JobLost},
				j.Status)
		}
		assert.Contains(t, failedIDs, lostJob.ID)
		assert.NotContains(t, failedIDs, cancelled.ID)
		none, err := s.Jobs.FailedSince(ctx, time.Now().Add(time.Hour), 50)
		require.NoError(t, err)
		assert.Empty(t, none)
	})

	t.Run("failure counts", func(t *testing.T) {
		bare := newTask(t, s, repo, "no pull request")
		bareJob := newJob(t, s, repo, bare)
		// Only one runner is paired at a time.
		_, err := s.Runners.Revoke(ctx, runner.ID)
		require.NoError(t, err)
		fresh := pairedRunner(t, s)
		_, err = s.Jobs.Claim(ctx, fresh.ID, 9, domain.HarnessOpenCode, "m", false)
		require.NoError(t, err)
		_, err = s.Jobs.Complete(ctx, bareJob.ID, domain.JobSucceeded,
			"changes not verified", "", "", fresh.ID, false, nil)
		require.NoError(t, err)

		counts, err := s.Jobs.FailureCounts(ctx, time.Now().Add(-time.Hour),
			time.Now().Add(-time.Hour))
		require.NoError(t, err)
		assert.GreaterOrEqual(t, counts.JobsWithoutPR, 1)
		assert.GreaterOrEqual(t, counts.UnverifiedOutcome, 1)
		assert.Contains(t, counts.NoPRJobs, "T-"+itoa(bare.Number)+" "+bareJob.ID.String())
	})
}

// routineAuthor is who the contract attributes its routine jobs to.
const routineAuthor = "system:routine"

func routinesContract(t *testing.T, s Stores) {
	ctx := context.Background()
	repo := newRepo(t, s)
	name := "routine-" + uuid.NewString()

	saved, err := s.Routines.Save(ctx, domain.Routine{
		Name: name, RepoID: repo.ID, Enabled: true, IntervalMinutes: 30,
		UpdatedBy: creator,
	})
	require.NoError(t, err)
	assert.Equal(t, name, saved.Name)
	assert.True(t, saved.Enabled)
	assert.Equal(t, 30, saved.IntervalMinutes)

	t.Run("save changes an existing routine", func(t *testing.T) {
		changed, saveErr := s.Routines.Save(ctx, domain.Routine{
			Name: name, RepoID: repo.ID, Enabled: false, IntervalMinutes: 60,
			UpdatedBy: "agent:a",
		})
		require.NoError(t, saveErr)
		assert.False(t, changed.Enabled)
		assert.Equal(t, 60, changed.IntervalMinutes)
		assert.Equal(t, "agent:a", changed.UpdatedBy)
		assert.True(t, saved.CreatedAt.Equal(changed.CreatedAt))

		_, err = s.Routines.Save(ctx, domain.Routine{
			Name: "orphan-" + uuid.NewString(), RepoID: uuid.New(),
		})
		require.ErrorIs(t, err, database.ErrResourceNotFound)
	})

	t.Run("get and list", func(t *testing.T) {
		got, getErr := s.Routines.Get(ctx, repo.ID, name)
		require.NoError(t, getErr)
		assert.Equal(t, 60, got.IntervalMinutes)
		_, err = s.Routines.Get(ctx, repo.ID, "missing-"+uuid.NewString())
		require.ErrorIs(t, err, database.ErrResourceNotFound)
		list, listErr := s.Routines.List(ctx)
		require.NoError(t, listErr)
		var names []string
		for _, r := range list {
			names = append(names, r.Name)
		}
		assert.Contains(t, names, name)
	})

	t.Run("due", func(t *testing.T) {
		isDue := func() bool {
			due, dueErr := s.Routines.Due(ctx)
			require.NoError(t, dueErr)
			for _, r := range due {
				if r.Name == name && r.RepoID == repo.ID {
					return true
				}
			}
			return false
		}
		assert.False(t, isDue(), "disabled")
		_, err = s.Routines.Save(ctx, domain.Routine{
			Name: name, RepoID: repo.ID, Enabled: true, IntervalMinutes: 0,
		})
		require.NoError(t, err)
		assert.False(t, isDue(), "manual only")
		_, err = s.Routines.Save(ctx, domain.Routine{
			Name: name, RepoID: repo.ID, Enabled: true, IntervalMinutes: 15,
		})
		require.NoError(t, err)
		assert.True(t, isDue())

		job, jobErr := s.Jobs.Create(ctx, domain.Job{
			RepoID: repo.ID, Routine: name, Prompt: "p", Branch: "b",
			CreatedBy: routineAuthor,
		})
		require.NoError(t, jobErr)
		assert.Equal(t, uuid.Nil, job.TaskID)
		assert.Equal(t, name, job.Routine)
		assert.False(t, isDue(), "a job is queued")

		_, jobErr = s.Jobs.Create(ctx, domain.Job{
			RepoID: repo.ID, Routine: name, Prompt: "p", Branch: "b",
			CreatedBy: routineAuthor,
		})
		require.ErrorIs(t, jobErr, database.ErrResourceConflict, "one unfinished job")

		last, jobErr := s.Jobs.LastForRoutine(ctx, repo.ID, name)
		require.NoError(t, jobErr)
		assert.Equal(t, job.ID, last.ID)
		cancelled, jobErr := s.Jobs.CancelRoutine(ctx, repo.ID, name)
		require.NoError(t, jobErr)
		assert.Equal(t, domain.JobCancelled, cancelled.Status)
		_, jobErr = s.Jobs.CancelRoutine(ctx, repo.ID, name)
		require.ErrorIs(t, jobErr, database.ErrResourceNotFound)
		assert.False(t, isDue(), "run within its interval")
		_, jobErr = s.Jobs.LastForRoutine(ctx, repo.ID, "none-"+uuid.NewString())
		require.ErrorIs(t, jobErr, database.ErrResourceNotFound)
	})

	t.Run("a name exists once per repo", func(t *testing.T) {
		other := newRepo(t, s)
		_, saveErr := s.Routines.Save(ctx, domain.Routine{
			Name: name, RepoID: other.ID, Enabled: true, IntervalMinutes: 5,
			UpdatedBy: creator,
		})
		require.NoError(t, saveErr)
		mine, getErr := s.Routines.Get(ctx, repo.ID, name)
		require.NoError(t, getErr)
		theirs, getErr := s.Routines.Get(ctx, other.ID, name)
		require.NoError(t, getErr)
		assert.Equal(t, 15, mine.IntervalMinutes)
		assert.Equal(t, 5, theirs.IntervalMinutes)

		job, jobErr := s.Jobs.Create(ctx, domain.Job{
			RepoID: other.ID, Routine: name, Prompt: "p", Branch: "b",
			CreatedBy: routineAuthor,
		})
		require.NoError(t, jobErr, "the other repo's routine has its own active job")
		last, jobErr := s.Jobs.LastForRoutine(ctx, repo.ID, name)
		require.NoError(t, jobErr)
		assert.NotEqual(t, job.ID, last.ID)
		cancelled, jobErr := s.Jobs.CancelRoutine(ctx, other.ID, name)
		require.NoError(t, jobErr)
		assert.Equal(t, job.ID, cancelled.ID)

		_, delErr := s.Routines.Delete(ctx, other.ID, name)
		require.NoError(t, delErr)
		_, getErr = s.Routines.Get(ctx, repo.ID, name)
		require.NoError(t, getErr, "deleting one repo's routine leaves the other's")
	})

	t.Run("delete returns the routine", func(t *testing.T) {
		deleted, delErr := s.Routines.Delete(ctx, repo.ID, name)
		require.NoError(t, delErr)
		assert.Equal(t, name, deleted.Name)
		_, err = s.Routines.Delete(ctx, repo.ID, name)
		require.ErrorIs(t, err, database.ErrResourceNotFound)
	})
}

func eventsContract(t *testing.T, s Stores) {
	ctx := context.Background()
	repo := newRepo(t, s)
	job := newJob(t, s, repo, newTask(t, s, repo, "events"))

	require.NoError(t, s.Events.Append(ctx, job.ID, []int32{1, 2, 3},
		[]string{"a", "b", "c"}, []string{"p1", "p2", "p3"}))
	require.NoError(t, s.Events.Append(ctx, job.ID, []int32{3, 4},
		[]string{"x", "d"}, []string{"dup", "p4"}), "a retried batch adds nothing twice")

	after, err := s.Events.After(ctx, job.ID, 1, 2)
	require.NoError(t, err)
	require.Len(t, after, 2)
	assert.Equal(t, 2, after[0].Seq)
	assert.Equal(t, "p3", after[1].Payload, "the first copy of seq 3 stays")
	assert.Equal(t, "c", after[1].Kind)
	assert.WithinDuration(t, time.Now(), after[0].CreatedAt, time.Minute)

	last, err := s.Events.Last(ctx, job.ID, 2)
	require.NoError(t, err)
	require.Len(t, last, 2)
	assert.Equal(t, []int{3, 4}, []int{last[0].Seq, last[1].Seq})

	none, err := s.Events.After(ctx, uuid.New(), 0, 10)
	require.NoError(t, err)
	assert.Empty(t, none)

	n, err := s.Events.DeleteBefore(ctx, time.Now().Add(-time.Hour))
	require.NoError(t, err)
	assert.Zero(t, n)
	n, err = s.Events.DeleteBefore(ctx, time.Now().Add(time.Hour))
	require.NoError(t, err)
	assert.GreaterOrEqual(t, n, int64(4))
	last, err = s.Events.Last(ctx, job.ID, 10)
	require.NoError(t, err)
	assert.Empty(t, last)
}

func pullRequestsContract(t *testing.T, s Stores) {
	ctx := context.Background()
	repo := newRepo(t, s)
	a := newTask(t, s, repo, "linked a")
	b := newTask(t, s, repo, "linked b")
	prefix := "https://github.com/o/r/pull/" + uuid.NewString()[:8] + "-"

	t.Run("linked", func(t *testing.T) {
		require.NoError(t, s.Linked.Upsert(ctx, domain.LinkedPullRequest{
			URL: prefix + "1", TaskID: a.ID, State: "open", CI: "pending",
		}))
		require.NoError(t, s.Linked.UpsertMany(ctx, []domain.LinkedPullRequest{
			{URL: prefix + "1", TaskID: b.ID, State: "open", CI: "failing",
				Review: "approved", Mergeable: "conflicting"},
			{URL: prefix + "2", TaskID: a.ID, State: "merged"},
		}))
		require.NoError(t, s.Linked.UpsertMany(ctx, nil))

		forA, err := s.Linked.ByTask(ctx, a.ID)
		require.NoError(t, err)
		require.Len(t, forA, 2)
		assert.Equal(t, prefix+"2", forA[0].URL, "newest read first")
		assert.Equal(t, "pending", forA[1].CI)

		forB, err := s.Linked.ByTask(ctx, b.ID)
		require.NoError(t, err)
		require.Len(t, forB, 1)
		assert.Equal(t, "conflicting", forB[0].Mergeable)
		assert.Equal(t, "approved", forB[0].Review)

		require.NoError(t, s.Linked.Upsert(ctx, domain.LinkedPullRequest{
			URL: prefix + "1", TaskID: a.ID, State: "merged",
		}))
		forA, err = s.Linked.ByTask(ctx, a.ID)
		require.NoError(t, err)
		assert.Equal(t, "merged", forA[0].State)

		open, err := s.Linked.Open(ctx, 100)
		require.NoError(t, err)
		var urls []string
		for _, p := range open {
			urls = append(urls, p.URL+"|"+p.TaskID.String())
		}
		assert.Contains(t, urls, prefix+"1|"+b.ID.String())
		assert.NotContains(t, urls, prefix+"1|"+a.ID.String())
		assert.NotContains(t, urls, prefix+"2|"+a.ID.String())

		forURLs, err := s.Linked.TasksForURLs(ctx, []string{prefix + "1", prefix + "none"})
		require.NoError(t, err)
		assert.ElementsMatch(t, []uuid.UUID{a.ID, b.ID}, forURLs[prefix+"1"])
		assert.NotContains(t, forURLs, prefix+"none")
		forURLs, err = s.Linked.TasksForURLs(ctx, nil)
		require.NoError(t, err)
		assert.Empty(t, forURLs)

		got, err := s.Tasks.Get(ctx, b.ID)
		require.NoError(t, err)
		assert.Equal(t, prefix+"1", got.PRURL)
		assert.Equal(t, "failing", got.PRCI)
		assert.Equal(t, "conflicting", got.PRMergeable)
	})

	t.Run("lingering", func(t *testing.T) {
		count := func() int {
			ps, err := s.Lingering.Gating(ctx)
			require.NoError(t, err)
			return len(ps)
		}
		replace := func(ps []domain.LingeringPullRequest) error {
			return s.Lingering.ReplaceMany(ctx,
				map[uuid.UUID][]domain.LingeringPullRequest{repo.ID: ps})
		}
		before := count()
		stuck := domain.LingeringPullRequest{
			URL: prefix + "10", RepoID: repo.ID, Number: 10, Branch: "agent/10",
			HeadSHA: "h1", Lingering: true, Reason: domain.LingerConflicting,
		}
		fine := domain.LingeringPullRequest{
			URL: prefix + "11", RepoID: repo.ID, Number: 11, Branch: "agent/11",
			HeadSHA: "h2",
		}
		both := []domain.LingeringPullRequest{stuck, fine}
		require.NoError(t, replace(both))
		assert.Equal(t, before+1, count())
		gating, err := s.Lingering.Gating(ctx)
		require.NoError(t, err)
		assert.Contains(t, gating, domain.LingeringPullRequest{
			URL: stuck.URL, RepoID: repo.ID, Number: 10, Branch: "agent/10",
			HeadSHA: "h1", Lingering: true, Reason: domain.LingerConflicting,
		})

		tried, err := s.Lingering.Tried(ctx, repo.ID)
		require.NoError(t, err)
		assert.Empty(t, tried)
		require.NoError(t, s.Lingering.MarkTried(ctx, stuck.URL, "h1"))
		tried, err = s.Lingering.Tried(ctx, repo.ID)
		require.NoError(t, err)
		assert.Equal(t, map[string]string{stuck.URL: "h1"}, tried)

		require.NoError(t, s.Lingering.MarkFailed(ctx, stuck.URL, "h1"))
		assert.Equal(t, before, count(), "a failed fix at the head stops gating")

		stuck.HeadSHA = "h3"
		onlyStuck := []domain.LingeringPullRequest{stuck}
		require.NoError(t, replace(onlyStuck))
		assert.Equal(t, before+1, count(), "a new head gates again")
		tried, err = s.Lingering.Tried(ctx, repo.ID)
		require.NoError(t, err)
		assert.Equal(t, "h1", tried[stuck.URL], "the tried head is kept")

		require.NoError(t, replace(nil))
		assert.Equal(t, before, count())
	})
}

func ciContract(t *testing.T, s Stores) {
	ctx := context.Background()
	owner := "owner-" + uuid.NewString()

	v, both, err := s.CI.Record(ctx, owner, "r", "sha1", true, true)
	require.NoError(t, err)
	assert.False(t, both)
	assert.Equal(t, domain.CIVerdicts{}, v)

	v, both, err = s.CI.Record(ctx, owner, "r", "sha1", false, false)
	require.NoError(t, err)
	assert.True(t, both)
	assert.Equal(t, domain.CIVerdicts{Local: true, CI: false}, v)

	_, both, err = s.CI.Record(ctx, owner, "r", "sha1", false, true)
	require.NoError(t, err)
	assert.False(t, both, "a commit is compared once")

	_, both, err = s.CI.Record(ctx, owner, "r", "sha2", false, true)
	require.NoError(t, err)
	assert.False(t, both)
}
