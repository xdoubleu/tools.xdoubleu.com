package factory_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/internal/kit/constants"
)

func routineEnv(t *testing.T) jobEnv {
	t.Helper()
	env := browserJobEnv(t)
	clean := func() {
		_, err := testDB.Exec(context.Background(), "DELETE FROM factory.jobs")
		require.NoError(t, err)
		_, err = testDB.Exec(context.Background(), "DELETE FROM factory.routines")
		require.NoError(t, err)
	}
	clean()
	t.Cleanup(clean)
	return env
}

func (e jobEnv) saveRoutine(
	t *testing.T,
	name string,
	enabled bool,
	interval int32,
) {
	t.Helper()
	_, err := e.tasks.SaveRoutine(context.Background(), &factoryv1.SaveRoutineRequest{
		Name: name, RepoId: seededRepoID(t), Enabled: enabled, IntervalMinutes: interval,
	})
	require.NoError(t, err)
}

func (e jobEnv) routines(t *testing.T) []*factoryv1.Routine {
	t.Helper()
	resp, err := e.tasks.ListRoutines(context.Background(),
		&factoryv1.ListRoutinesRequest{})
	require.NoError(t, err)
	return resp.Routines
}

func TestAManuallyRunRoutineRunsToTheEndWithoutATask(t *testing.T) {
	env := routineEnv(t)
	env.saveRoutine(t, "noop", false, 0)

	resp, err := env.tasks.RunRoutine(context.Background(),
		&factoryv1.RunRoutineRequest{Name: "noop", RepoId: seededRepoID(t)})
	require.NoError(t, err)
	assert.Equal(t, "noop", resp.Job.Routine)
	assert.Empty(t, resp.Job.TaskId)

	_, err = env.tasks.RunRoutine(context.Background(),
		&factoryv1.RunRoutineRequest{Name: "noop", RepoId: seededRepoID(t)})
	assert.Equal(t, connect.CodeAlreadyExists, code(err), "one unfinished job at a time")

	claimed := env.claim(t)
	require.NotNil(t, claimed)
	assert.Equal(t, "noop", claimed.Routine)
	assert.Empty(t, claimed.TaskId)
	assert.Empty(t, claimed.McpClientId)
	assert.Equal(t, "agent/routine-noop", claimed.Branch)

	stop, err := env.runner.CheckIn(bearer(env.token),
		&factoryv1.CheckInRequest{JobId: claimed.Id})
	require.NoError(t, err)
	assert.False(t, stop.Stop)
	_, err = env.runner.AddJobComment(bearer(env.token),
		&factoryv1.AddJobCommentRequest{JobId: claimed.Id, Body: "working"})
	require.NoError(t, err)

	_, err = env.runner.CompleteJob(bearer(env.token), &factoryv1.CompleteJobRequest{
		JobId: claimed.Id, Succeeded: true, Outcome: "No-op ran." + strings.Repeat("x", 3000),
	})
	require.NoError(t, err)

	list := env.routines(t)
	require.Len(t, list, 1)
	require.NotNil(t, list[0].LastJob)
	assert.Equal(t, factoryv1.JobStatus_JOB_STATUS_SUCCEEDED, list[0].LastJob.Status)
	outcome := list[0].LastJob.Outcome
	assert.True(t, strings.HasPrefix(outcome, "No-op ran."))
	assert.Less(t, len(outcome), 2100, "a long outcome is truncated")
}

func TestStopRoutineCancelsItsJob(t *testing.T) {
	env := routineEnv(t)
	env.saveRoutine(t, "noop", false, 0)
	_, err := env.tasks.StopRoutine(context.Background(),
		&factoryv1.StopRoutineRequest{Name: "noop", RepoId: seededRepoID(t)})
	assert.Equal(t, connect.CodeAlreadyExists, code(err), "nothing to stop")

	_, err = env.tasks.RunRoutine(context.Background(),
		&factoryv1.RunRoutineRequest{Name: "noop", RepoId: seededRepoID(t)})
	require.NoError(t, err)
	claimed := env.claim(t)
	require.NotNil(t, claimed)

	stopped, err := env.tasks.StopRoutine(context.Background(),
		&factoryv1.StopRoutineRequest{Name: "noop", RepoId: seededRepoID(t)})
	require.NoError(t, err)
	assert.Equal(t, factoryv1.JobStatus_JOB_STATUS_CANCELLED, stopped.Job.Status)

	stop, err := env.runner.CheckIn(bearer(env.token),
		&factoryv1.CheckInRequest{JobId: claimed.Id})
	require.NoError(t, err)
	assert.True(t, stop.Stop)
}

func TestOnlyAnAdminChangesOrRunsARoutine(t *testing.T) {
	env := routineEnv(t)
	env.saveRoutine(t, "noop", false, 0)

	_, err := newClientKeepingBoard(t, true, constants.ChannelMCP).SaveRoutine(
		context.Background(), &factoryv1.SaveRoutineRequest{
			Name: "noop", RepoId: seededRepoID(t), Enabled: false, IntervalMinutes: 5,
		})
	require.NoError(t, err, "an admin outside the browser")

	for name, other := range map[string]factoryv1connect.TaskServiceClient{
		"not an admin": newClientKeepingBoard(t, false, constants.ChannelBrowser),
	} {
		_, err = other.SaveRoutine(context.Background(), &factoryv1.SaveRoutineRequest{
			Name: "noop", RepoId: seededRepoID(t), Enabled: true, IntervalMinutes: 5,
		})
		assert.Equal(t, connect.CodePermissionDenied, code(err), name)
		_, err = other.RunRoutine(context.Background(),
			&factoryv1.RunRoutineRequest{Name: "noop", RepoId: seededRepoID(t)})
		assert.Equal(t, connect.CodePermissionDenied, code(err), name)
		_, err = other.StopRoutine(context.Background(),
			&factoryv1.StopRoutineRequest{Name: "noop", RepoId: seededRepoID(t)})
		assert.Equal(t, connect.CodePermissionDenied, code(err), name)
		_, err = other.DeleteRoutine(context.Background(),
			&factoryv1.DeleteRoutineRequest{Name: "noop", RepoId: seededRepoID(t)})
		assert.Equal(t, connect.CodePermissionDenied, code(err), name)
	}
}

func TestDeleteRoutineRemovesItAndCancelsItsJobButKeepsPastJobs(t *testing.T) {
	env := routineEnv(t)
	env.saveRoutine(t, "noop", false, 0)
	_, err := env.tasks.RunRoutine(context.Background(),
		&factoryv1.RunRoutineRequest{Name: "noop", RepoId: seededRepoID(t)})
	require.NoError(t, err)

	_, err = env.tasks.DeleteRoutine(context.Background(),
		&factoryv1.DeleteRoutineRequest{Name: "noop", RepoId: seededRepoID(t)})
	require.NoError(t, err)
	assert.Empty(t, env.routines(t))

	var status string
	require.NoError(t, testDB.QueryRow(context.Background(),
		`SELECT status FROM factory.jobs WHERE routine = 'noop'`).Scan(&status))
	assert.Equal(t, "cancelled", status)

	_, err = env.tasks.DeleteRoutine(context.Background(),
		&factoryv1.DeleteRoutineRequest{Name: "noop", RepoId: seededRepoID(t)})
	assert.Equal(t, connect.CodeNotFound, code(err))
}

func TestSaveRoutineRefusesABadNameOrInterval(t *testing.T) {
	env := routineEnv(t)
	for _, in := range []*factoryv1.SaveRoutineRequest{
		{Name: "Bad Name", RepoId: seededRepoID(t)},
		{Name: "ok", RepoId: seededRepoID(t), IntervalMinutes: -1},
	} {
		_, err := env.tasks.SaveRoutine(context.Background(), in)
		assert.Equal(t, connect.CodeInvalidArgument, code(err))
	}
}

func TestTheScheduleQueuesADueRoutineOnceAndSkipsTheRest(t *testing.T) {
	env := routineEnv(t)
	env.saveRoutine(t, "due", true, 60)
	env.saveRoutine(t, "off", false, 60)
	env.saveRoutine(t, "manual", true, 0)

	require.NoError(t, env.app.EnqueueRoutinesNow(context.Background()))
	require.NoError(t, env.app.EnqueueRoutinesNow(context.Background()))

	var queued int
	require.NoError(t, testDB.QueryRow(context.Background(),
		`SELECT count(*) FROM factory.jobs WHERE status = 'queued'`).Scan(&queued))
	assert.Equal(t, 1, queued)
	claimed := env.claim(t)
	require.NotNil(t, claimed)
	assert.Equal(t, "due", claimed.Routine)

	// Finished within its interval: not due again yet.
	_, err := env.runner.CompleteJob(bearer(env.token),
		&factoryv1.CompleteJobRequest{JobId: claimed.Id, Succeeded: true})
	require.NoError(t, err)
	require.NoError(t, env.app.EnqueueRoutinesNow(context.Background()))
	assert.Nil(t, env.claim(t))
}

func TestThePausedBoardQueuesNoRoutine(t *testing.T) {
	env := routineEnv(t)
	env.saveRoutine(t, "due", true, 60)
	_, err := env.tasks.SetPickupPaused(context.Background(),
		&factoryv1.SetPickupPausedRequest{Paused: true})
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = env.tasks.SetPickupPaused(context.Background(),
			&factoryv1.SetPickupPausedRequest{Paused: false})
	})

	require.NoError(t, env.app.EnqueueRoutinesNow(context.Background()))
	assert.Nil(t, env.claim(t))
}

func TestTheSeedMigrationListsBothRoutinesAndIsIdempotent(t *testing.T) {
	env := routineEnv(t)
	raw, err := os.ReadFile("migrations/20261116070046_seed_routines.sql")
	require.NoError(t, err)
	up := strings.SplitN(string(raw), "-- +goose Down", 2)[0]
	for range 2 {
		_, err = testDB.Exec(context.Background(), up)
		require.NoError(t, err)
	}

	got := map[string]*factoryv1.Routine{}
	for _, r := range env.routines(t) {
		got[r.Name] = r
	}
	require.Len(t, got, 2)
	assert.True(t, got["nightly-maintenance-sweep"].Enabled)
	assert.Equal(t, int32(1440), got["nightly-maintenance-sweep"].IntervalMinutes)
	assert.True(t, got["posthog-ux-discovery"].Enabled)
	assert.Equal(t, int32(10080), got["posthog-ux-discovery"].IntervalMinutes)

	_, err = testDB.Exec(context.Background(),
		`UPDATE factory.routines SET enabled = false WHERE name = 'posthog-ux-discovery'`)
	require.NoError(t, err)
	_, err = testDB.Exec(context.Background(), up)
	require.NoError(t, err)
	for _, r := range env.routines(t) {
		if r.Name == "posthog-ux-discovery" {
			assert.False(t, r.Enabled, "an existing row stays as it is")
		}
	}
}

func TestSlackWordsARoutinesEnvironmentFaultAsTheRunners(t *testing.T) {
	routineEnv(t)
	env, slack := slackEnv(t)
	env.saveRoutine(t, "noop", false, 0)
	_, err := env.tasks.RunRoutine(context.Background(),
		&factoryv1.RunRoutineRequest{Name: "noop", RepoId: seededRepoID(t)})
	require.NoError(t, err)
	claimed := env.claim(t)

	_, err = env.runner.CompleteJob(bearer(env.token), &factoryv1.CompleteJobRequest{
		JobId: claimed.Id, Limited: true,
		Outcome: "Runner environment fault: the Nix store is unreadable; task requeued.",
	})
	require.NoError(t, err)

	assert.Contains(t, slack.last(), ":wrench: Routine noop: Runner environment fault")
	assert.NotContains(t, slack.last(), "usage limit")
}

func TestARoutineTheUsageLimitStoppedIsQueuedAgain(t *testing.T) {
	env := routineEnv(t)
	env.saveRoutine(t, "noop", false, 0)
	_, err := env.tasks.RunRoutine(context.Background(),
		&factoryv1.RunRoutineRequest{Name: "noop", RepoId: seededRepoID(t)})
	require.NoError(t, err)
	claimed := env.claim(t)

	_, err = env.runner.CompleteJob(bearer(env.token), &factoryv1.CompleteJobRequest{
		JobId: claimed.Id, Limited: true,
		Outcome: "Stopped: the Claude usage limit was reached.",
	})
	require.NoError(t, err)

	list := env.routines(t)
	require.Len(t, list, 1)
	require.NotNil(t, list[0].LastJob)
	assert.NotEqual(t, claimed.Id, list[0].LastJob.Id, "the limited run is queued again")
	assert.Equal(t, factoryv1.JobStatus_JOB_STATUS_QUEUED, list[0].LastJob.Status)
}

func TestSlackSaysWhenALimitedRoutineCantBeQueuedAgain(t *testing.T) {
	routineEnv(t)
	env, slack := slackEnv(t)
	env.saveRoutine(t, "noop", false, 0)
	_, err := env.tasks.RunRoutine(context.Background(),
		&factoryv1.RunRoutineRequest{Name: "noop", RepoId: seededRepoID(t)})
	require.NoError(t, err)
	claimed := env.claim(t)
	_, err = testDB.Exec(context.Background(),
		`DELETE FROM factory.routines WHERE name = 'noop'`)
	require.NoError(t, err)

	_, err = env.runner.CompleteJob(bearer(env.token), &factoryv1.CompleteJobRequest{
		JobId: claimed.Id, Limited: true,
		Outcome: "Stopped: the Claude usage limit was reached.",
	})
	require.NoError(t, err)

	assert.Contains(t, slack.last(),
		":x: Routine noop stopped at the usage limit and couldn't be queued again")
}
