package factory_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

func TestAGreenDependencyPullRequestIsMerged(t *testing.T) {
	env, gh := githubEnv(t)
	gh.dependencyPull(3705, []string{"dependencies"}, githubapp.CIPassing)

	require.NoError(t, env.poll(t))

	assert.Equal(t, []int{3705}, gh.merges)
	assert.Empty(t, gh.armed)
	assert.Empty(t, gh.closed)
}

func TestAGreenDependencyPullRequestGitHubWillNotMergeYetIsArmed(t *testing.T) {
	env, gh := githubEnv(t)
	gh.dependencyPull(3705, []string{"dependencies"}, githubapp.CIPassing)
	gh.refuseMerge(3705, "Head branch is behind")

	require.NoError(t, env.poll(t))

	assert.Equal(t, []int{3705}, gh.armed)
	assert.Empty(t, gh.closed)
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
	assert.Empty(t, gh.armed)
}

func TestADependencyPullRequestIsSkippedWhenItIsNotReadyOrNotOne(t *testing.T) {
	env, gh := githubEnv(t)
	gh.dependencyPull(1, []string{"dependencies"}, githubapp.CIPending)
	gh.dependencyPull(2, []string{"dependencies"}, githubapp.CIFailing)
	gh.dependencyPull(3, []string{"feature"}, githubapp.CIPassing)
	gh.dependencyPull(4, []string{"dependencies"}, githubapp.CIPassing)
	gh.comments[4] = []githubapp.Comment{
		{Author: "renovate[bot]", Body: "factory:breaking"},
		{Author: "stranger", Body: "factory:breaking"},
	}
	gh.mu.Lock()
	gh.open[3].SameRepo = true
	gh.mu.Unlock()

	require.NoError(t, env.poll(t))

	assert.Equal(t, []int{4}, gh.merges, "only the untrusted-flag one is green")
	assert.Empty(t, gh.armed)
	assert.Empty(t, gh.closed)
}
