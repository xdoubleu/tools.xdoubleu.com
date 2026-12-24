package factory_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/internal/platform/factory/githubapp"
	"tools.xdoubleu.com/platform/api/domain"
)

func TestJobStatsRankPhasesAndCountOnlyTheFirstSettledCIRun(t *testing.T) {
	env, gh := githubEnv(t)
	_, err := testDB.Exec(context.Background(), "DELETE FROM factory.jobs")
	require.NoError(t, err)

	task := env.newTask(t, "stats")
	env.run(t, task.Id)
	job := env.claim(t)
	_, err = env.runner.CompleteJob(bearer(env.token), &factoryv1.CompleteJobRequest{
		JobId: job.Id, Succeeded: true, PrUrl: pullURL(77),
		Timings: &factoryv1.JobTimings{
			AgentSeconds: 120, GatesSeconds: 30, CiSeconds: 300, TotalSeconds: 450,
		},
	})
	require.NoError(t, err)

	pending := githubapp.PullRequestStatus{
		State:      githubapp.StateOpen,
		CI:         githubapp.CIPending,
		Review:     "",
		Mergeable:  "",
		MergeSHA:   "",
		HeadSHA:    "",
		Armed:      false,
		RequiredCI: "",
	}
	red, green := pending, pending
	red.CI, green.CI = githubapp.CIFailing, githubapp.CIPassing
	for _, st := range []githubapp.PullRequestStatus{pending, red, green} {
		gh.answer(77, st, nil)
		require.NoError(t, env.poll(t))
	}

	session := mcpSessionOn(t, env.app, asUser(domain.RoleAgent))
	res, err := callTool(t, session, "factory_job_stats", map[string]any{})
	require.NoError(t, err)

	assert.InDelta(t, 0, res["first_ci_green_rate"], 0, "the red run came first")
	assert.Equal(t, job.Id, str(t, res, "first_red_runs", 0, "job_id"))
	assert.Equal(t, pullURL(77), str(t, res, "first_red_runs", 0, "pr_url"))
	days, ok := res["days"].([]any)
	require.True(t, ok)
	require.Len(t, days, 1)
	phases := map[string]float64{}
	list, ok := res["phases"].([]any)
	require.True(t, ok)
	for _, p := range list {
		m, isMap := p.(map[string]any)
		require.True(t, isMap)
		phases[m["phase"].(string)], _ = m["median_seconds"].(float64)
	}
	assert.InDelta(t, 120, phases["agent"], 0)
	assert.InDelta(t, 30, phases["gates"], 0, "the gates phase is stored")
	assert.InDelta(t, 450, phases["total"], 0)
	assert.Contains(t, phases, "pickup")
}

func TestJobStatsHaveNoRateWithoutSettledRuns(t *testing.T) {
	env, _ := githubEnv(t)
	_, err := testDB.Exec(context.Background(), "DELETE FROM factory.jobs")
	require.NoError(t, err)

	session := mcpSessionOn(t, env.app, asUser(domain.RoleAgent))
	res, err := callTool(t, session, "factory_job_stats", map[string]any{"days": 500})
	require.NoError(t, err)
	assert.Nil(t, res["first_ci_green_rate"])
}
