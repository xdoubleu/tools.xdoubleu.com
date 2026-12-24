package factory_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/factory/api/outbound/githubapp"
)

type lingerRow struct {
	head, reason, failed string
	lingering            bool
}

// lingerRows is what the poller recorded of armed pull requests, by address.
func lingerRows(t *testing.T) map[string]lingerRow {
	t.Helper()
	rows, err := testDB.Query(context.Background(), `
		SELECT url, head_sha, reason, failed_head_sha, lingering
		FROM factory.lingering_pull_requests`)
	require.NoError(t, err)
	defer rows.Close()
	out := map[string]lingerRow{}
	for rows.Next() {
		var url string
		var r lingerRow
		require.NoError(t, rows.Scan(&url, &r.head, &r.reason, &r.failed, &r.lingering))
		out[url] = r
	}
	require.NoError(t, rows.Err())
	return out
}

// armedPull lists an open pull request of the repo itself, answering as armed.
func (gh *fakeGitHub) armedPull(
	number int,
	head, mergeable, requiredCI string,
) string {
	url := pullURL(number)
	gh.mu.Lock()
	gh.open = append(gh.open, githubapp.OpenPullRequest{
		URL: url, Number: number, Title: "", Branch: "branch", Body: "",
		SameRepo: true, Author: "", Labels: nil,
	})
	gh.mu.Unlock()
	gh.answer(number, githubapp.PullRequestStatus{
		State: githubapp.StateOpen, CI: "", Review: "", Mergeable: mergeable,
		MergeSHA: "", HeadSHA: head, Armed: true, RequiredCI: requiredCI,
	}, nil)
	return url
}

func TestEveryArmedSameRepoPullRequestIsRecordedWithoutALinkedTask(t *testing.T) {
	env, gh := githubEnv(t)
	conflict := gh.armedPull(901, "h1", githubapp.MergeConflicting, "passing")
	red := gh.armedPull(902, "h2", "", githubapp.CIFailing)
	pending := gh.armedPull(903, "h3", "", githubapp.CIPending)
	green := gh.armedPull(904, "h4", "", githubapp.CIPassing)
	behind := gh.armedPull(905, "h5", githubapp.MergeBehind, "")

	require.NoError(t, env.poll(t))

	rows := lingerRows(t)
	assert.Equal(
		t,
		lingerRow{head: "h1", reason: "conflicting", failed: "", lingering: true},
		rows[conflict],
	)
	assert.Equal(
		t,
		lingerRow{head: "h2", reason: "ci_failed", failed: "", lingering: true},
		rows[red],
	)
	assert.Equal(
		t,
		lingerRow{head: "h3", reason: "", failed: "", lingering: false},
		rows[pending],
		"pending CI is not lingering",
	)
	assert.Equal(
		t,
		lingerRow{head: "h4", reason: "", failed: "", lingering: false},
		rows[green],
	)
	assert.Equal(
		t,
		lingerRow{head: "h5", reason: "", failed: "", lingering: false},
		rows[behind],
		"behind is not lingering",
	)
}

func TestPullRequestsThatAreNotArmedOrFromAForkAreSkipped(t *testing.T) {
	env, gh := githubEnv(t)
	unarmed := gh.armedPull(911, "h1", "", githubapp.CIFailing)
	gh.answer(911, githubapp.PullRequestStatus{
		State: githubapp.StateOpen, CI: "", Review: "", Mergeable: "", MergeSHA: "",
		HeadSHA: "h1", Armed: false, RequiredCI: githubapp.CIFailing,
	}, nil)
	fork := gh.armedPull(912, "h2", githubapp.MergeConflicting, githubapp.CIFailing)
	gh.mu.Lock()
	gh.open[len(gh.open)-1].SameRepo = false
	gh.mu.Unlock()

	require.NoError(t, env.poll(t))

	rows := lingerRows(t)
	assert.NotContains(t, rows, unarmed)
	assert.NotContains(t, rows, fork)
	assert.NotContains(t, gh.polled, 912, "a fork's pull request is never read")
}

func TestARecordedPullRequestFollowsItsHeadAndKeepsTheFailedFixHead(t *testing.T) {
	env, gh := githubEnv(t)
	url := gh.armedPull(921, "h1", "", githubapp.CIFailing)
	require.NoError(t, env.poll(t))
	_, err := testDB.Exec(context.Background(), `
		UPDATE factory.lingering_pull_requests SET failed_head_sha = 'h1' WHERE url = $1`,
		url)
	require.NoError(t, err)

	gh.answer(921, githubapp.PullRequestStatus{
		State: githubapp.StateOpen, CI: "", Review: "", Mergeable: "", MergeSHA: "",
		HeadSHA: "h2", Armed: true, RequiredCI: githubapp.CIPassing,
	}, nil)
	require.NoError(t, env.poll(t))

	assert.Equal(
		t,
		lingerRow{head: "h2", reason: "", failed: "h1", lingering: false},
		lingerRows(t)[url],
	)
}

func TestAPullRequestThatLeavesTheArmedSetIsForgotten(t *testing.T) {
	env, gh := githubEnv(t)
	disarmed := gh.armedPull(931, "h1", "", githubapp.CIFailing)
	merged := gh.armedPull(932, "h2", "", githubapp.CIFailing)
	require.NoError(t, env.poll(t))
	require.Contains(t, lingerRows(t), disarmed)
	require.Contains(t, lingerRows(t), merged)

	gh.answer(931, githubapp.PullRequestStatus{
		State: githubapp.StateOpen, CI: "", Review: "", Mergeable: "", MergeSHA: "",
		HeadSHA: "h1", Armed: false, RequiredCI: githubapp.CIFailing,
	}, nil)
	gh.mu.Lock()
	gh.open = gh.open[:len(gh.open)-1]
	gh.mu.Unlock()
	require.NoError(t, env.poll(t))

	rows := lingerRows(t)
	assert.NotContains(t, rows, disarmed)
	assert.NotContains(t, rows, merged)
}

func TestAFailedReadKeepsWhatWasRecordedAndSurfacesTheError(t *testing.T) {
	env, gh := githubEnv(t)
	kept := gh.armedPull(941, "h1", "", githubapp.CIFailing)
	require.NoError(t, env.poll(t))
	boom := errors.New("boom")
	gh.answer(941, githubapp.PullRequestStatus{
		State: "", CI: "", Review: "", Mergeable: "", MergeSHA: "", HeadSHA: "",
		Armed: false, RequiredCI: "",
	}, boom)

	require.ErrorIs(t, env.poll(t), boom)

	assert.Contains(t, lingerRows(t), kept)
}

func TestAListingFailureLeavesTheRecordsAlone(t *testing.T) {
	env, gh := githubEnv(t)
	kept := gh.armedPull(951, "h1", "", githubapp.CIFailing)
	require.NoError(t, env.poll(t))
	gh.mu.Lock()
	gh.listErr = errors.New("listing down")
	gh.mu.Unlock()

	require.Error(t, env.poll(t))

	assert.Contains(t, lingerRows(t), kept)
}

func TestAnArmedGreenMergeablePullRequestIsSquashMergedAndTheRestAreNot(t *testing.T) {
	env, gh := githubEnv(t)
	gh.armedPull(921, "h1", "", githubapp.CIPassing)
	gh.armedPull(922, "h2", "", githubapp.CIPending)
	gh.armedPull(923, "h3", githubapp.MergeBehind, githubapp.CIPassing)
	gh.armedPull(924, "h4", "", githubapp.CIFailing)
	gh.armedPull(925, "h5", "", githubapp.CIPassing)
	gh.refuseMerge(925, "Pull request is not mergeable")

	require.NoError(t, env.poll(t))

	assert.ElementsMatch(t, []int{921, 925}, gh.merges)
}
