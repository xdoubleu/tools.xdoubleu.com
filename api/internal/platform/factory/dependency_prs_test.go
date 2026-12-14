package factory_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/wardkeep/githubapp"
)

// dependencyPull lists an open, unarmed pull request of the repo itself.
func (gh *fakeGitHub) dependencyPull(number int, labels []string, requiredCI string) {
	gh.mu.Lock()
	gh.open = append(gh.open, githubapp.OpenPullRequest{
		URL: pullURL(number), Number: number, Title: "", Branch: "renovate/x", Body: "",
		SameRepo: true, Author: "renovate[bot]", Labels: labels,
	})
	gh.mu.Unlock()
	gh.answer(number, githubapp.PullRequestStatus{
		State: githubapp.StateOpen, CI: "", Review: "", Mergeable: "",
		MergeSHA: "", HeadSHA: "head", Armed: false, RequiredCI: requiredCI,
	}, nil)
}

func TestADependencyPullRequestFlaggedBreakingByTheOwnerIsClosed(t *testing.T) {
	env, gh := githubEnv(t)
	gh.dependencyPull(3699, []string{"dependencies"}, githubapp.CIPassing)
	gh.comments[3699] = []githubapp.Comment{
		{Author: "xdoubleu", Body: "cross-spawn v8 breaks execa. factory:breaking"},
	}

	require.NoError(t, env.poll(t))

	assert.Equal(t, []int{3699}, gh.closed)
	assert.Empty(t, gh.merges)
}

func TestAGreenDependencyPullRequestIsLeftToRenovate(t *testing.T) {
	env, gh := githubEnv(t)
	gh.dependencyPull(1, []string{"dependencies"}, githubapp.CIPassing)
	gh.dependencyPull(4, []string{"dependencies"}, githubapp.CIPassing)
	gh.comments[4] = []githubapp.Comment{
		{Author: "renovate[bot]", Body: "factory:breaking"},
		{Author: "stranger", Body: "factory:breaking"},
	}

	require.NoError(t, env.poll(t))

	assert.Empty(t, gh.merges)
	assert.Empty(t, gh.closed)
	assert.Empty(t, holdTasks(t, env, pullURL(1)), "no Needs you item")
}

func TestAHeldDependencyPullRequestIsInNeedsYouWithItsReasonUntilClosed(t *testing.T) {
	env, gh := githubEnv(t)
	t.Cleanup(func() {
		_, err := testDB.Exec(context.Background(),
			"DELETE FROM factory.linked_pull_requests WHERE url = $1", pullURL(3801))
		require.NoError(t, err)
	})
	gh.dependencyPull(3801, []string{"dependencies", "owner-review"},
		githubapp.CIPassing)
	gh.mu.Lock()
	gh.open[len(gh.open)-1].Body = "Bump.\n\n> Held for owner review: the auth engine is pre-1.0.\n"
	gh.mu.Unlock()

	require.NoError(t, env.poll(t))

	hold := holdTask(t, env, pullURL(3801))
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_NEEDS_YOU, hold.Status)
	assert.Contains(t, hold.Title, "the auth engine is pre-1.0")

	gh.mu.Lock()
	gh.open = nil
	gh.mu.Unlock()
	gh.answer(3801, ended(githubapp.StateClosed), nil)
	require.NoError(t, env.poll(t))

	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_DONE,
		env.task(t, hold.Id).Task.Status)
}
