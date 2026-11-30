package factory_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
)

const handedOffBranch = "agent/chat-carry-on"

// pinTask pins a task to a runner and its local branch, as a hand-off does.
func pinTask(t *testing.T, taskID string, runnerID uuid.UUID, branch string) {
	t.Helper()
	_, err := testDB.Exec(context.Background(),
		`UPDATE factory.tasks SET runner_id = $2, runner_branch = $3
		WHERE number = $1`,
		strings.TrimPrefix(taskID, "T-"), runnerID, branch)
	require.NoError(t, err)
}

func pairedRunnerID(t *testing.T) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	require.NoError(t, testDB.QueryRow(context.Background(),
		`SELECT id FROM factory.runners WHERE revoked_at IS NULL`).Scan(&id))
	return id
}

// goneRunner is a revoked runner, one that will not come back.
func goneRunner(t *testing.T) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	require.NoError(t, testDB.QueryRow(context.Background(), `
		INSERT INTO factory.runners (name, created_by, revoked_at)
		VALUES ('Old Mac', 'test', now()) RETURNING id`).Scan(&id))
	return id
}

func TestAHandedOffTaskRunsOnItsRunnerFromTheChatsBranch(t *testing.T) {
	env := browserJobEnv(t)
	task := env.newTask(t, "Carry on")
	pinTask(t, task.Id, pairedRunnerID(t), handedOffBranch)

	job := env.run(t, task.Id)
	assert.Equal(t, handedOffBranch, job.Branch)

	claimed := env.claim(t)
	require.NotNil(t, claimed)
	assert.Equal(t, handedOffBranch, claimed.Branch)
	assert.True(t, claimed.LocalBranch)
}

func TestAnOrdinaryTaskKeepsItsOwnBranchAndNeedsNoLocalClone(t *testing.T) {
	env := browserJobEnv(t)
	task := env.newTask(t, "Plain")
	env.run(t, task.Id)

	claimed := env.claim(t)
	require.NotNil(t, claimed)
	assert.Contains(t, claimed.Branch, "-plain")
	assert.False(t, claimed.LocalBranch)
}

func TestATaskPinnedToAnotherRunnerIsNotClaimable(t *testing.T) {
	env := browserJobEnv(t)
	task := env.newTask(t, "Elsewhere")
	pinTask(t, task.Id, goneRunner(t), handedOffBranch)
	env.run(t, task.Id)

	assert.Nil(t, env.claim(t))
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_PROGRESS,
		env.task(t, task.Id).Task.Status)
}

func TestAPinnedJobWaitingOnAGoneRunnerSendsTheTaskToNeedsYou(t *testing.T) {
	env := browserJobEnv(t)
	task := env.newTask(t, "Orphaned")
	pinTask(t, task.Id, goneRunner(t), handedOffBranch)
	job := env.run(t, task.Id)
	_, err := testDB.Exec(context.Background(),
		`UPDATE factory.jobs SET created_at = now() - interval '1 hour' WHERE id::text = $1`,
		job.Id)
	require.NoError(t, err)

	assert.Nil(t, env.claim(t))

	got := env.task(t, task.Id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_NEEDS_YOU, got.Task.Status)
	require.NotEmpty(t, got.Comments)
	assert.Contains(t, got.Comments[len(got.Comments)-1].Body, handedOffBranch)
}
