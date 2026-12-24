package factory_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
)

// testingWithVerify makes a task in Testing whose merged job declared verify.
func (e jobEnv) testingWithVerify(t *testing.T, verify string) string {
	t.Helper()
	task := e.newTask(t, "verify "+uuid.NewString())
	e.run(t, task.Id)
	claimed := e.claim(t)
	_, err := e.runner.CompleteJob(bearer(e.token), &factoryv1.CompleteJobRequest{
		JobId: claimed.Id, Succeeded: true, Outcome: "Done.\n" + verify,
	})
	require.NoError(t, err)
	_, err = testDB.Exec(context.Background(), `
		UPDATE factory.jobs SET pr_url = $2 WHERE id = $1`, claimed.Id, ownPull)
	require.NoError(t, err)
	setStatus(t, task.Id, "testing")
	return task.Id
}

// laterJob finishes a job of another task with the outcome.
func (e jobEnv) laterJob(t *testing.T, outcome string) {
	t.Helper()
	other := e.newTask(t, "later "+uuid.NewString())
	e.run(t, other.Id)
	claimed := e.claim(t)
	_, err := e.runner.CompleteJob(bearer(e.token), &factoryv1.CompleteJobRequest{
		JobId: claimed.Id, Succeeded: true, Outcome: outcome,
	})
	require.NoError(t, err)
}

func (e jobEnv) reconcile(t *testing.T) {
	t.Helper()
	require.NoError(t, e.app.ReconcileBoardNow(context.Background()))
}

func TestAnAutoJobTaskClosesAfterALaterJobPassesItsGates(t *testing.T) {
	env := browserJobEnv(t)
	id := env.testingWithVerify(t, "Verify: auto: job")

	env.reconcile(t)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_TESTING, env.status(t, id))

	env.laterJob(t, "Done.\nChecks: lint=fail, test=pass")
	env.reconcile(t)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_TESTING, env.status(t, id),
		"a job with a failing gate proves nothing")

	env.laterJob(t, "Done.\nChecks: lint=pass, test=pass")
	env.reconcile(t)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_DONE, env.status(t, id))
	assert.Contains(t, lastComment(env.task(t, id)), "passed its gates")
}

func TestOwnerReviewAndUndeclaredTasksStayInTesting(t *testing.T) {
	env := browserJobEnv(t)
	ids := []string{
		env.testingWithVerify(t, "Verify: owner: tap the button"),
		env.testingWithVerify(t, "Verify: review"),
		env.testingWithVerify(t, "no declaration"),
		env.testingWithVerify(t, "Verify: auto: unknown-signal"),
		env.testingWithVerify(t, "Verify: auto: deploy"),
	}
	env.laterJob(t, "Done.\nChecks: lint=pass, test=pass")
	env.reconcile(t)
	for _, id := range ids {
		assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_TESTING, env.status(t, id))
	}
}

func TestAnAutoRoutineTaskFollowsTheRoutinesNextRun(t *testing.T) {
	env := browserJobEnv(t)
	repo := seededRepoID(t)
	id := env.testingWithVerify(t, "Verify: auto: routine:nightly")
	env.reconcile(t)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_TESTING, env.status(t, id))

	for status, want := range map[string]factoryv1.TaskStatus{
		"succeeded": factoryv1.TaskStatus_TASK_STATUS_DONE,
		"failed":    factoryv1.TaskStatus_TASK_STATUS_READY,
		"running":   factoryv1.TaskStatus_TASK_STATUS_TESTING,
	} {
		task := env.testingWithVerify(t, "Verify: auto: routine:nightly")
		_, err := testDB.Exec(context.Background(), `
			INSERT INTO factory.jobs (repo_id, routine, status, prompt, branch,
				created_by, started_at)
			VALUES ($1, 'nightly', $2, '', '', 'system', now())`, repo, status)
		require.NoError(t, err)
		env.reconcile(t)
		assert.Equal(t, want, env.status(t, task), status)
		_, err = testDB.Exec(context.Background(),
			`DELETE FROM factory.jobs WHERE routine = 'nightly'`)
		require.NoError(t, err)
	}
}
