package factory_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/factory/api/outbound/githubapp"
	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
)

func red(head string) githubapp.PullRequestStatus {
	return githubapp.PullRequestStatus{
		State: githubapp.StateOpen, CI: githubapp.CIFailing, Review: "", Mergeable: "",
		MergeSHA: "", HeadSHA: head, Armed: true, RequiredCI: githubapp.CIFailing,
	}
}

func green(head string) githubapp.PullRequestStatus {
	return githubapp.PullRequestStatus{
		State: githubapp.StateOpen, CI: githubapp.CIPassing, Review: "", Mergeable: "",
		MergeSHA: "", HeadSHA: head, Armed: true, RequiredCI: githubapp.CIPassing,
	}
}

// completeWithSession ends a job on a pull request, leaving a session to resume.
func completeWithSession(t *testing.T, env jobEnv, jobID, prURL string) {
	t.Helper()
	_, err := env.runner.CompleteJob(bearer(env.token), &factoryv1.CompleteJobRequest{
		JobId: jobID, Succeeded: true, Outcome: "Did it.", PrUrl: prURL,
		SessionId: "sess-1",
	})
	require.NoError(t, err)
}

// parked runs a task to a pull request it stays parked on in Waiting.
func parked(
	t *testing.T,
	env jobEnv,
	title string,
) (*factoryv1.Task, *factoryv1.ClaimedJob) {
	t.Helper()
	task := env.newTask(t, title)
	env.run(t, task.Id)
	job := env.claim(t)
	completeWithSession(t, env, job.Id, pullURL(42))
	require.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_PROGRESS,
		env.task(t, task.Id).Task.Status)
	return task, job
}

func backdateParked(t *testing.T, hours int) {
	t.Helper()
	_, err := testDB.Exec(context.Background(),
		`UPDATE factory.task_wait SET parked_at = now() - make_interval(hours => $2)
		WHERE kind = 'pull_request' AND pr_url = $1`, pullURL(42), hours)
	require.NoError(t, err)
}

func TestAParkedTaskStaysParkedWhileCIIsPendingOrGreen(t *testing.T) {
	env, gh := githubEnv(t)
	task, _ := parked(t, env, "waits")
	pending := green("h1")
	pending.RequiredCI = githubapp.CIPending
	gh.answer(42, pending, nil)
	require.NoError(t, env.poll(t))
	gh.answer(42, green("h1"), nil)
	require.NoError(t, env.poll(t))

	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_PROGRESS,
		env.task(t, task.Id).Task.Status)
	assert.Nil(t, env.claim(t))
}

func TestARedCIResumesTheParkedSessionAndMovesTheTaskBackToWork(t *testing.T) {
	env, gh := githubEnv(t)
	task, job := parked(t, env, "red")
	gh.answer(42, red("h1"), nil)

	require.NoError(t, env.poll(t))

	got := env.task(t, task.Id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_PROGRESS, got.Task.Status)
	next := env.claim(t)
	require.NotNil(t, next)
	assert.Equal(t, job.Branch, next.Branch)
	assert.Equal(t, "sess-1", next.ResumeSessionId)
	assert.Contains(t, next.Prompt, "ci-pass")
}

func TestAConflictResumesTheParkedSession(t *testing.T) {
	env, gh := githubEnv(t)
	task, _ := parked(t, env, "conflicts")
	gh.answer(42, conflicting("h1"), nil)

	require.NoError(t, env.poll(t))

	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_PROGRESS,
		env.task(t, task.Id).Task.Status)
	next := env.claim(t)
	require.NotNil(t, next)
	assert.Contains(t, next.Prompt, "Merge origin/")
	assert.Equal(t, "sess-1", next.ResumeSessionId)
}

func TestAParkedTaskResumedThreeTimesGoesToNeedsYou(t *testing.T) {
	env, gh := githubEnv(t)
	task, _ := parked(t, env, "flaky")
	for i, head := range []string{"h1", "h2", "h3"} {
		gh.answer(42, red(head), nil)
		require.NoError(t, env.poll(t), i)
		next := env.claim(t)
		require.NotNil(t, next, i)
		completeWithSession(t, env, next.Id, pullURL(42))
		require.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_PROGRESS,
			env.task(t, task.Id).Task.Status)
	}
	gh.answer(42, red("h4"), nil)

	require.NoError(t, env.poll(t))

	got := env.task(t, task.Id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_NEEDS_YOU, got.Task.Status)
	assert.Contains(t, got.Comments[len(got.Comments)-1].Body, "resumed 3 times")
	assert.Contains(t, got.Comments[len(got.Comments)-1].Body, "fails ci-pass")
	assert.Nil(t, env.claim(t))
}

func TestATaskParkedForTooLongGoesToNeedsYou(t *testing.T) {
	env, gh := githubEnv(t)
	task, _ := parked(t, env, "slow")
	backdateParked(t, 7)
	gh.answer(42, green("h1"), nil)
	gh.refuseMerge(42, "Required status check is expected.")

	require.NoError(t, env.poll(t))

	got := env.task(t, task.Id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_NEEDS_YOU, got.Task.Status)
	assert.Contains(t, got.Comments[len(got.Comments)-1].Body, "without a merge")
	assert.Contains(t, got.Comments[len(got.Comments)-1].Body,
		"refused by GitHub: Required status check is expected.")
}

func TestAGreenMergeablePullRequestThatDidNotMergeIsMergedByTheFactory(t *testing.T) {
	env, gh := githubEnv(t)
	task, _ := parked(t, env, "stuck green")
	backdateParked(t, 7)
	gh.answer(42, green("h2"), nil)

	require.NoError(t, env.poll(t))

	assert.Equal(t, []int{42}, gh.merges)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_PROGRESS,
		env.task(t, task.Id).Task.Status, "a merged pull request is not escalated")
}

func TestARepairedTaskGetsARetroAfterTheMergeThatMovesNothing(t *testing.T) {
	env, gh := githubEnv(t)
	task, _ := parked(t, env, "repaired")
	gh.answer(42, red("h1"), nil)
	require.NoError(t, env.poll(t))
	completeWithSession(t, env, env.claim(t).Id, pullURL(42))
	gh.answer(42, ended(githubapp.StateMerged), nil)

	require.NoError(t, env.poll(t))

	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_TESTING,
		env.task(t, task.Id).Task.Status)
	retro := env.claim(t)
	require.NotNil(t, retro)
	assert.Equal(t, "sess-1", retro.ResumeSessionId)
	assert.Contains(t, retro.Prompt, "factory-retro")
	_, err := env.runner.CompleteJob(bearer(env.token), &factoryv1.CompleteJobRequest{
		JobId: retro.Id, Succeeded: true, Outcome: "Filed nothing.",
	})
	require.NoError(t, err)

	got := env.task(t, task.Id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_TESTING, got.Task.Status)
	assert.Contains(t, got.Comments[len(got.Comments)-1].Body, "Retro after the merge")
	require.NoError(t, env.poll(t))
	assert.Nil(t, env.claim(t))
}

func TestATaskMergedWithoutRepairsGetsNoRetro(t *testing.T) {
	env, gh := githubEnv(t)
	_, _ = parked(t, env, "clean")
	gh.answer(42, ended(githubapp.StateMerged), nil)

	require.NoError(t, env.poll(t))

	assert.Nil(t, env.claim(t))
}

func TestALostRetroJobLeavesTheMergedTaskWhereItIs(t *testing.T) {
	env, gh := githubEnv(t)
	task, _ := parked(t, env, "retro lost")
	gh.answer(42, red("h1"), nil)
	require.NoError(t, env.poll(t))
	completeWithSession(t, env, env.claim(t).Id, pullURL(42))
	gh.answer(42, ended(githubapp.StateMerged), nil)
	require.NoError(t, env.poll(t))
	retro := env.claim(t)
	require.NotNil(t, retro)
	env.lose(t, retro.Id)

	_, err := env.tasks.ListTasks(context.Background(), &factoryv1.ListTasksRequest{})
	require.NoError(t, err)

	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_TESTING,
		env.task(t, task.Id).Task.Status)
}
