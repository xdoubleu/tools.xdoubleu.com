package factory_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/internal/platform/factory"
	"tools.xdoubleu.com/internal/platform/factory/githubapp"
)

// reviewHeldPull is an open same-repo pull request that names no task.
func reviewHeldPull(number int, author string) githubapp.OpenPullRequest {
	return githubapp.OpenPullRequest{
		URL: pullURL(number), Number: number, Title: "Update a dependency",
		Branch: "renovate/x", Body: "Bump it.", SameRepo: true, Author: author,
		Labels: nil,
	}
}

func TestAReviewRequiredPullRequestNotifiesTheOwner(t *testing.T) {
	setRequireReview(t)
	env, slack := slackEnv(t)
	task := env.newTask(t, "review")
	env.run(t, task.Id)

	complete(t, env, env.claim(t).Id, true, ownPull)

	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_REVIEW,
		env.task(t, task.Id).Task.Status)
	assert.Contains(t, slack.last(), ownPull, "the owner hears of the review")
}

func TestAParkedTasksPullRequestMergingMovesItToTesting(t *testing.T) {
	env, gh := githubEnv(t)
	task := env.newTask(t, "parks")
	env.run(t, task.Id)
	complete(t, env, env.claim(t).Id, true, pullURL(42))
	require.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_PROGRESS,
		env.task(t, task.Id).Task.Status)

	// Open with CI pending keeps it parked.
	gh.answer(42, githubapp.PullRequestStatus{
		State: githubapp.StateOpen, CI: githubapp.CIPending, Review: "",
		Mergeable: "", MergeSHA: "", HeadSHA: "", Armed: false, RequiredCI: "",
	}, nil)
	require.NoError(t, env.poll(t))
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_PROGRESS,
		env.task(t, task.Id).Task.Status)

	gh.answer(42, ended(githubapp.StateMerged), nil)
	require.NoError(t, env.poll(t))

	got := env.task(t, task.Id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_TESTING, got.Task.Status)
	assert.Nil(t, got.Task.Wait, "the wait is spent")
	assert.Contains(t, lastComment(got), "was merged: "+pullURL(42))
}

func TestAReviewHeldPullRequestThatNamesNoTaskGetsOne(t *testing.T) {
	setRequireReview(t)
	t.Cleanup(func() {
		_, err := testDB.Exec(context.Background(),
			"DELETE FROM factory.linked_pull_requests WHERE url = $1", pullURL(901))
		require.NoError(t, err)
	})
	slack := &fakeSlack{mu: sync.Mutex{}, texts: nil}
	gh := newFakeGitHub()
	env := newJobEnvWith(t, true, "browser",
		factory.WithGitHub(gh), factory.WithNotifier(slack, boardURL))
	gh.mu.Lock()
	gh.open = append(gh.open, reviewHeldPull(901, "renovate[bot]"))
	gh.mu.Unlock()

	require.NoError(t, env.poll(t))

	hold := holdTask(t, env, pullURL(901))
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_REVIEW, hold.Status)
	assert.Contains(t, hold.Labels, "routine-found")
	assert.Contains(t, slack.last(), pullURL(901), "the owner hears of it")

	got := env.task(t, hold.Id)
	require.Len(t, got.PullRequests, 1)
	assert.Equal(t, pullURL(901), got.PullRequests[0].Url, "linked to the pull request")

	// A repeat poll files nothing more.
	require.NoError(t, env.poll(t))
	assert.Len(t, holdTasks(t, env, pullURL(901)), 1)
}

func TestAnAutoMergeReposUnlinkedPullRequestGetsNoHoldTask(t *testing.T) {
	env, gh := githubEnv(t)
	gh.mu.Lock()
	gh.open = append(gh.open, reviewHeldPull(902, "renovate[bot]"))
	gh.mu.Unlock()

	require.NoError(t, env.poll(t))

	assert.Empty(t, holdTasks(t, env, pullURL(902)))
}

// holdTask is the one task whose title names url.
func holdTask(t *testing.T, env jobEnv, url string) *factoryv1.Task {
	t.Helper()
	tasks := holdTasks(t, env, url)
	require.Len(t, tasks, 1)
	return tasks[0]
}

func holdTasks(t *testing.T, env jobEnv, url string) []*factoryv1.Task {
	t.Helper()
	list, err := env.tasks.ListTasks(context.Background(), &factoryv1.ListTasksRequest{})
	require.NoError(t, err)
	var out []*factoryv1.Task
	for _, task := range list.Tasks {
		if strings.Contains(task.Title, url) {
			out = append(out, task)
		}
	}
	return out
}
