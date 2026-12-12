package factory_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/internal/platform/factory"
)

// waitsOn puts a new task in Waiting on the listed tasks.
func (e jobEnv) waitsOn(
	t *testing.T,
	kind factoryv1.WaitKind,
	deps ...string,
) string {
	t.Helper()
	task := e.newTask(t, "waits")
	_, err := e.tasks.MoveTask(context.Background(), &factoryv1.MoveTaskRequest{
		Id: task.Id, Status: factoryv1.TaskStatus_TASK_STATUS_WAITING,
		Wait: &factoryv1.WaitParams{Kind: kind, TaskIds: deps, Text: "blocked"},
	})
	require.NoError(t, err)
	return task.Id
}

func (e jobEnv) mergeTask(t *testing.T, id, sha string) {
	t.Helper()
	setStatus(t, id, "testing")
	_, err := testDB.Exec(context.Background(),
		`UPDATE factory.tasks SET merge_sha = $2 WHERE number = $1`,
		taskNumber(t, id), sha)
	require.NoError(t, err)
}

func (e jobEnv) resume(t *testing.T) {
	t.Helper()
	require.NoError(t, e.app.ResumeParkedNow(context.Background()))
}

func (e jobEnv) status(t *testing.T, id string) factoryv1.TaskStatus {
	t.Helper()
	return e.task(t, id).Task.Status
}

func TestATasksWaitEndsInPlaceOnceEveryBlockerMerged(t *testing.T) {
	env, _ := parkEnv(t)
	a, b := env.newTask(t, "a"), env.newTask(t, "b")
	id := env.waitsOn(t, factoryv1.WaitKind_WAIT_KIND_TASKS, a.Id, b.Id)

	env.mergeTask(t, a.Id, "sha-a")
	env.resume(t)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_BACKLOG, env.status(t, id))

	env.mergeTask(t, b.Id, "sha-b")
	env.resume(t)
	got := env.task(t, id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_BACKLOG, got.Task.Status)
	assert.Contains(t, lastComment(got), "merged")
	assert.Nil(t, got.Task.Wait)
}

func TestADeployWaitEndsInPlaceOnceEveryBlockerIsLive(t *testing.T) {
	feed := &digestFeed{value: atomic.Value{}, fail: atomic.Bool{}}
	feed.set(uuid.NewString())
	env, gh := githubEnv(t, factory.WithImageDigestSource(feed.read))
	dep := env.newTask(t, "dep")
	id := env.waitsOn(t, factoryv1.WaitKind_WAIT_KIND_DEPLOY, dep.Id)

	env.mergeTask(t, dep.Id, "dep-sha")
	env.resume(t)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_BACKLOG, env.status(t, id),
		"merged but not deployed")

	gh.mu.Lock()
	gh.live["dep-sha-2"] = true
	gh.mu.Unlock()
	// A "not yet" answer is cached for a while: a new commit sidesteps it.
	env.mergeTask(t, dep.Id, "dep-sha-2")
	env.resume(t)
	got := env.task(t, id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_BACKLOG, got.Task.Status)
	assert.Contains(t, lastComment(got), "deployed")
	assert.Nil(t, got.Task.Wait)
}

func TestABlockerClosedWithoutShippingSendsTheWaitingTaskToBacklog(t *testing.T) {
	env, _ := parkEnv(t)
	kept, dropped := env.newTask(t, "kept"), env.newTask(t, "dropped")
	id := env.waitsOn(t, factoryv1.WaitKind_WAIT_KIND_TASKS, kept.Id, dropped.Id)

	env.mergeTask(t, kept.Id, "sha-kept")
	setStatus(t, dropped.Id, "done")
	env.resume(t)

	got := env.task(t, id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_BACKLOG, got.Task.Status)
	assert.Contains(t, lastComment(got), dropped.Id)
	assert.NotContains(t, lastComment(got), kept.Id)
}

func TestAnOwnerWaitNeverMovesByItself(t *testing.T) {
	env, _ := parkEnv(t)
	id := env.waitsOn(t, factoryv1.WaitKind_WAIT_KIND_OWNER)
	env.resume(t)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_BACKLOG, env.status(t, id))
}

// closeWith runs a task's job to an outcome; Already-fixed closes the task Done.
func (e jobEnv) closeWith(t *testing.T, id, outcome string, succeeded bool) {
	t.Helper()
	e.run(t, id)
	claimed := e.claim(t)
	_, err := e.runner.CompleteJob(bearer(e.token), &factoryv1.CompleteJobRequest{
		JobId: claimed.Id, Succeeded: succeeded, Outcome: outcome,
	})
	require.NoError(t, err)
	setStatus(t, id, "done")
}

func (e jobEnv) waitAgain(t *testing.T, id, dep string) {
	t.Helper()
	_, err := e.tasks.MoveTask(context.Background(), &factoryv1.MoveTaskRequest{
		Id: id, Status: factoryv1.TaskStatus_TASK_STATUS_WAITING,
		Wait: &factoryv1.WaitParams{
			Kind: factoryv1.WaitKind_WAIT_KIND_TASKS, TaskIds: []string{dep}, Text: "again",
		},
	})
	require.NoError(t, err)
}

func TestABlockerThatWasAlreadyFixedRequeuesTheWaitingTaskOnce(t *testing.T) {
	env, _ := parkEnv(t)
	blocker := env.newTask(t, "blocker")
	id := env.waitsOn(t, factoryv1.WaitKind_WAIT_KIND_TASKS, blocker.Id)
	env.closeWith(t, blocker.Id, "Checked.\nAlready-fixed: run npm ci first", true)

	env.resume(t)
	got := env.task(t, id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_READY, got.Task.Status)
	assert.Contains(t, lastComment(got), "run npm ci first")

	// The same block again is not retried a second time.
	env.waitAgain(t, id, blocker.Id)
	env.resume(t)
	got = env.task(t, id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_BACKLOG, got.Task.Status)
	assert.Contains(t, lastComment(got), "Moved to Backlog")
}

func TestABlockerThatFailedStillSendsTheWaitingTaskToBacklog(t *testing.T) {
	env, _ := parkEnv(t)
	blocker := env.newTask(t, "blocker")
	id := env.waitsOn(t, factoryv1.WaitKind_WAIT_KIND_TASKS, blocker.Id)
	env.closeWith(t, blocker.Id, "Blocked: no network for flake.lock", false)

	env.resume(t)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_BACKLOG, env.status(t, id))
}
