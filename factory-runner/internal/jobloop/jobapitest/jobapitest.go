//nolint:exhaustruct,mnd,goconst // fixtures set what a case needs
package jobapitest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

// Fixture is a transport and the board behind it.
type Fixture struct {
	API jobloop.JobAPI
	// Token is a paired runner's device token.
	Token string
	// Queue puts a task's job in the queue and returns the task's reference.
	Queue func(t *testing.T) string
	// Stop stops the task's job as a human admin on the board would.
	Stop func(t *testing.T, taskRef string)
}

const harness = "claude_code"

// Run claims, checks in, completes and stops jobs through the fixture's API.
func Run(t *testing.T, newFixture func(t *testing.T) Fixture) {
	t.Helper()
	ctx := t.Context()

	t.Run("a bad token is refused", func(t *testing.T) {
		f := newFixture(t)
		_, err := f.API.ClaimJob(ctx, "frt_nope", 1, harness, "")
		require.Error(t, err)
		_, _, err = f.API.CheckIn(ctx, "frt_nope", "x", "")
		require.Error(t, err)
	})

	t.Run("an empty queue claims nothing", func(t *testing.T) {
		f := newFixture(t)
		job, err := f.API.ClaimJob(ctx, f.Token, 1, harness, "")
		require.NoError(t, err)
		assert.Nil(t, job)
	})

	t.Run("claim, check in, report and complete", func(t *testing.T) {
		f := newFixture(t)
		ref := f.Queue(t)
		job, err := f.API.ClaimJob(ctx, f.Token, 1, harness, "")
		require.NoError(t, err)
		require.NotNil(t, job)
		assert.Equal(t, ref, job.TaskID)
		assert.NotEmpty(t, job.ID)
		assert.NotEmpty(t, job.RepoOwner)
		assert.NotEmpty(t, job.Branch)
		assert.Positive(t, job.TimeLimitMinutes)

		stop, _, err := f.API.CheckIn(ctx, f.Token, job.ID, "session-1")
		require.NoError(t, err)
		assert.False(t, stop)

		require.NoError(t, f.API.AppendJobEvents(ctx, f.Token, job.ID,
			[]jobloop.EventLine{{Seq: 1, Line: "one"}, {Seq: 2, Line: "two"}}))
		// A retried batch repeats its numbers.
		require.NoError(t, f.API.AppendJobEvents(ctx, f.Token, job.ID,
			[]jobloop.EventLine{{Seq: 2, Line: "two"}}))
		require.NoError(t, f.API.AddJobComment(ctx, f.Token, job.ID, "halfway"))

		require.NoError(t, f.API.CompleteJob(ctx, f.Token, job.ID, jobloop.JobEnd{
			Succeeded: true, Outcome: "done", SessionID: "session-1",
			Times: &jobloop.PhaseTimes{Agent: time.Second}, Total: 2 * time.Second,
		}))
		require.Error(t, f.API.CompleteJob(ctx, f.Token, job.ID,
			jobloop.JobEnd{Succeeded: true, Outcome: "again"}),
			"a finished job cannot complete twice")

		stop, _, err = f.API.CheckIn(ctx, f.Token, job.ID, "session-1")
		require.NoError(t, err)
		assert.True(t, stop, "a finished job is no longer running")
		require.Error(t, f.API.AppendJobEvents(ctx, f.Token, job.ID,
			[]jobloop.EventLine{{Seq: 3, Line: "late"}}))
	})

	t.Run("a stopped job tells its runner to stop", func(t *testing.T) {
		f := newFixture(t)
		ref := f.Queue(t)
		job, err := f.API.ClaimJob(ctx, f.Token, 1, harness, "")
		require.NoError(t, err)
		require.NotNil(t, job)

		f.Stop(t, ref)

		stop, _, err := f.API.CheckIn(ctx, f.Token, job.ID, "")
		require.NoError(t, err)
		assert.True(t, stop)
		require.Error(t, f.API.AppendJobEvents(ctx, f.Token, job.ID,
			[]jobloop.EventLine{{Seq: 1, Line: "late"}}))
		require.Error(t, f.API.CompleteJob(ctx, f.Token, job.ID,
			jobloop.JobEnd{Outcome: "late"}))
	})

	t.Run("a task with a running job is not finished", func(t *testing.T) {
		f := newFixture(t)
		ref := f.Queue(t)
		job, err := f.API.ClaimJob(ctx, f.Token, 1, harness, "")
		require.NoError(t, err)
		require.NotNil(t, job)
		ids, err := f.API.ListFinishedTasks(ctx, f.Token, []string{ref})
		require.NoError(t, err)
		assert.Empty(t, ids)
	})
}
