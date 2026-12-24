package factory_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/factory/api/outbound/githubapp"
	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
)

// armedPullBy is armedPull on a branch that is not a task's, by author.
func (gh *fakeGitHub) armedPullBy(number int, author, head string) string {
	url := gh.armedPull(number, head, "", githubapp.CIFailing)
	gh.mu.Lock()
	defer gh.mu.Unlock()
	gh.open[len(gh.open)-1].Author = author
	return url
}

type repairJob struct{ alertKey, alertContext string }

func repairJobs(t *testing.T) []repairJob {
	t.Helper()
	rows, err := testDB.Query(context.Background(), `
		SELECT alert_key, alert_context FROM factory.jobs
		WHERE routine = 'red-pr-repair' ORDER BY created_at`)
	require.NoError(t, err)
	defer rows.Close()
	var out []repairJob
	for rows.Next() {
		var j repairJob
		require.NoError(t, rows.Scan(&j.alertKey, &j.alertContext))
		out = append(out, j)
	}
	require.NoError(t, rows.Err())
	return out
}

func cleanLingering(t *testing.T) {
	t.Helper()
	clean := func() {
		_, err := testDB.Exec(context.Background(),
			"DELETE FROM factory.tasks WHERE 'routine-found' = ANY(labels)")
		require.NoError(t, err)
	}
	clean()
	t.Cleanup(clean)
}

func TestARedPullRequestOfAPushableAuthorQueuesARepairScopedToItsHead(t *testing.T) {
	env, gh := githubEnv(t)
	cleanLingering(t)
	env.saveRoutine(t, "red-pr-repair", true, 0)
	t.Cleanup(func() {
		_, err := testDB.Exec(context.Background(),
			"DELETE FROM factory.jobs WHERE routine = 'red-pr-repair'")
		require.NoError(t, err)
	})
	url := gh.armedPullBy(910, "dependabot[bot]", "h1")

	require.NoError(t, env.poll(t))
	require.NoError(t, env.poll(t))

	jobs := repairJobs(t)
	require.Len(t, jobs, 1, "a job already queued is not doubled")
	assert.Equal(t, "lingering:"+url+"@h1", jobs[0].alertKey)
	assert.Contains(t, jobs[0].alertContext, `"reason":"ci_failed"`)
	assert.Empty(t, lingerRows(t)[url].failed, "queued, not yet failed")
	var tried string
	require.NoError(t, testDB.QueryRow(context.Background(),
		`SELECT tried_head_sha FROM factory.lingering_pull_requests WHERE url = $1`,
		url).Scan(&tried))
	assert.Equal(t, "h1", tried)
}

func TestAPullRequestOfAnyOtherAuthorIsLeftAlone(t *testing.T) {
	env, gh := githubEnv(t)
	cleanLingering(t)
	env.saveRoutine(t, "red-pr-repair", true, 0)
	t.Cleanup(func() {
		_, err := testDB.Exec(context.Background(),
			"DELETE FROM factory.jobs WHERE routine = 'red-pr-repair'")
		require.NoError(t, err)
	})
	gh.armedPullBy(911, "stranger", "h1")
	gh.armedPullBy(912, "", "h2")

	require.NoError(t, env.poll(t))

	assert.Empty(t, repairJobs(t))
}

func TestARepairThatLeavesTheSameHeadFilesOneRoutineFoundTask(t *testing.T) {
	env, gh := githubEnv(t)
	cleanLingering(t)
	env.saveRoutine(t, "red-pr-repair", true, 0)
	t.Cleanup(func() {
		_, err := testDB.Exec(context.Background(),
			"DELETE FROM factory.jobs WHERE routine = 'red-pr-repair'")
		require.NoError(t, err)
	})
	url := gh.armedPullBy(913, "renovate[bot]", "h1")
	require.NoError(t, env.poll(t))
	_, err := testDB.Exec(context.Background(),
		`UPDATE factory.jobs SET status = 'succeeded', finished_at = now()
		 WHERE routine = 'red-pr-repair'`)
	require.NoError(t, err)

	require.NoError(t, env.poll(t))
	require.NoError(t, env.poll(t))

	var n int
	require.NoError(t, testDB.QueryRow(context.Background(), `
		SELECT count(*) FROM factory.tasks
		WHERE 'routine-found' = ANY(labels) AND body LIKE '%' || $1 || '%'`,
		url).Scan(&n))
	assert.Equal(t, 1, n)
	assert.Equal(t, "h1", lingerRows(t)[url].failed)
	assert.Len(t, repairJobs(t), 1, "no second repair at the same head")
}

func TestARepairWhileItsJobStillRunsIsNotGivenUpOn(t *testing.T) {
	env, gh := githubEnv(t)
	cleanLingering(t)
	env.saveRoutine(t, "red-pr-repair", true, 0)
	t.Cleanup(func() {
		_, err := testDB.Exec(context.Background(),
			"DELETE FROM factory.jobs WHERE routine = 'red-pr-repair'")
		require.NoError(t, err)
	})
	url := gh.armedPullBy(914, "xdoubleu", "h1")

	require.NoError(t, env.poll(t))
	require.NoError(t, env.poll(t))

	var n int
	require.NoError(t, testDB.QueryRow(context.Background(), `
		SELECT count(*) FROM factory.tasks
		WHERE 'routine-found' = ANY(labels) AND body LIKE '%' || $1 || '%'`,
		url).Scan(&n))
	assert.Zero(t, n)
}

func TestARedArmedPullRequestOfATaskGetsAFixJobThenNeedsYou(t *testing.T) {
	env, gh := githubEnv(t)
	task := env.newTask(t, "reddish")
	env.run(t, task.Id)
	job := env.claim(t)
	complete(t, env, job.Id, true, pullURL(43))
	gh.openLinked(pullURL(43), 43, "Task: reddish ("+task.Id+")")
	gh.open[0].Branch = job.Branch
	gh.answer(43, githubapp.PullRequestStatus{
		State: githubapp.StateOpen, CI: githubapp.CIFailing, Review: "", Mergeable: "",
		MergeSHA: "", HeadSHA: "head1", Armed: true, RequiredCI: githubapp.CIFailing,
	}, nil)

	require.NoError(t, env.poll(t))

	next := env.claim(t)
	require.NotNil(t, next)
	assert.Equal(t, job.Branch, next.Branch)
	assert.Contains(t, next.Prompt, "ci:head1")
	complete(t, env, next.Id, true, pullURL(43))

	require.NoError(t, env.poll(t))

	got := env.task(t, task.Id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_NEEDS_YOU, got.Task.Status)
	assert.Contains(t, got.Comments[len(got.Comments)-1].Body, "fails ci-pass")
}

func TestATaskLinkedPullRequestOnAnyBranchGetsTheTasksFixJobNotTheRepairRoutine(
	t *testing.T,
) {
	env, gh := githubEnv(t)
	cleanLingering(t)
	env.saveRoutine(t, "red-pr-repair", true, 0)
	t.Cleanup(func() {
		_, err := testDB.Exec(context.Background(),
			"DELETE FROM factory.jobs WHERE routine = 'red-pr-repair'")
		require.NoError(t, err)
	})
	task := env.newTask(t, "started by hand")
	setStatus(t, task.Id, "in_progress")
	url := gh.armedPull(915, "h1", githubapp.MergeConflicting, githubapp.CIPassing)
	gh.mu.Lock()
	gh.open[len(gh.open)-1].Branch = "fix/manual-branch"
	gh.open[len(gh.open)-1].Body = "Task: started by hand (" + task.Id + ")"
	gh.open[len(gh.open)-1].Author = "xdoubleu"
	gh.mu.Unlock()

	require.NoError(t, env.poll(t))

	assert.Empty(t, repairJobs(t), "the task's own job fixes its pull request")
	list, err := env.tasks.ListTasks(context.Background(), &factoryv1.ListTasksRequest{})
	require.NoError(t, err)
	handler := ""
	for _, p := range list.LingeringPulls {
		if p.Url == url {
			handler = p.Handler
		}
	}
	assert.Equal(t, "fix_job", handler)
	next := env.claim(t)
	require.NotNil(t, next)
	assert.Equal(t, task.Id, next.TaskId)
	assert.Equal(t, "fix/manual-branch", next.Branch)
	assert.Contains(t, next.Prompt, "conflict:h1")
}

func TestTheBoardNamesWhatHandlesEachPullRequestHoldingPickup(t *testing.T) {
	env, gh := githubEnv(t)
	cleanLingering(t)
	url := gh.armedPullBy(960, "dependabot[bot]", "h1")
	t.Cleanup(func() {
		_, err := testDB.Exec(context.Background(),
			"DELETE FROM factory.lingering_pull_requests WHERE url = $1", url)
		require.NoError(t, err)
	})
	_, delErr := testDB.Exec(context.Background(),
		"DELETE FROM factory.routines WHERE name = 'red-pr-repair'")
	require.NoError(t, delErr)
	handler := func() string {
		list, err := env.tasks.ListTasks(context.Background(), &factoryv1.ListTasksRequest{})
		require.NoError(t, err)
		for _, p := range list.LingeringPulls {
			if p.Url == url {
				assert.Equal(t, "ci_failed", p.Reason)
				return p.Handler
			}
		}
		return "absent"
	}

	require.NoError(t, env.poll(t))
	assert.Equal(t, "routine_off", handler())

	env.saveRoutine(t, "red-pr-repair", true, 0)
	t.Cleanup(func() {
		_, jobErr := testDB.Exec(context.Background(),
			"DELETE FROM factory.jobs WHERE routine = 'red-pr-repair'")
		require.NoError(t, jobErr)
	})
	assert.Equal(t, "none", handler(), "enabled but no job queued yet")

	require.NoError(t, env.poll(t))
	assert.Equal(t, "fix_job", handler())
}
