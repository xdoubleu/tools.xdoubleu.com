package factory_test

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/internal/kit/constants"
	"tools.xdoubleu.com/internal/platform/factory"
)

const seededRepoName = "tools.xdoubleu.com"

func seededRepo(t *testing.T, repos []*factoryv1.Repo) *factoryv1.Repo {
	t.Helper()
	for _, r := range repos {
		if r.Id == seededRepoID(t) {
			return r
		}
	}
	require.FailNow(t, "seeded repo not listed")
	return nil
}

func TestRepoRowShowsWhetherTheInstallationCoversIt(t *testing.T) {
	gh := newFakeGitHub()
	app := newAppWith(true, constants.ChannelBrowser, factory.WithGitHub(gh))
	client := factoryv1connect.NewRepoServiceClient(
		connect.NewClient(newTransport(t, app)))

	list := func() *factoryv1.Repo {
		resp, err := client.ListRepos(context.Background(), &factoryv1.ListReposRequest{})
		require.NoError(t, err)
		return seededRepo(t, resp.Repos)
	}

	covered := list()
	assert.Equal(t, factoryv1.GitHubAccess_GIT_HUB_ACCESS_COVERED, covered.GithubAccess)
	assert.Empty(t, covered.GithubInstallUrl)

	gh.uncovered[seededRepoName] = true
	missing := list()
	assert.Equal(t,
		factoryv1.GitHubAccess_GIT_HUB_ACCESS_NOT_COVERED, missing.GithubAccess)
	assert.Equal(t, "https://gh/install", missing.GithubInstallUrl)
}

func TestRepoAccessIsUnknownWithoutAnApp(t *testing.T) {
	resp, err := repoClient(t).ListRepos(context.Background(),
		&factoryv1.ListReposRequest{})
	require.NoError(t, err)
	assert.Equal(t, factoryv1.GitHubAccess_GIT_HUB_ACCESS_UNSPECIFIED,
		seededRepo(t, resp.Repos).GithubAccess)
}

func TestRunRefusesATaskOnARepoTheInstallationDoesNotCover(t *testing.T) {
	env, gh := githubEnv(t)
	gh.uncovered[seededRepoName] = true
	task := env.newTask(t, "uncovered")

	_, err := env.tasks.RunTask(context.Background(),
		&factoryv1.RunTaskRequest{TaskId: task.Id})
	require.Error(t, err)
	assert.Equal(t, connect.CodeAlreadyExists, code(err))
	assert.Contains(t, err.Error(), "https://gh/install")
	assert.Nil(t, env.claim(t), "no job was queued")

	gh.uncovered[seededRepoName] = false
	env.run(t, task.Id)
}

func TestPickupBlocksAReadyTaskOnAnUncoveredRepoAndSaysWhy(t *testing.T) {
	env, gh := githubEnv(t)
	autoPickup(t, true)
	gh.uncovered[seededRepoName] = true
	task := seedTask(t, "uncovered", "Do it.", "ready", nil)

	assert.Nil(t, env.claim(t))
	env.assertSkipped(t, task, "isn't installed")
	got := env.task(t, task.ref()).Task
	assert.Contains(t, got.PickupBlockReason, "https://gh/install")
}
