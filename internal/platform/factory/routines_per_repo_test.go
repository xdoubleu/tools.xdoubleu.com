package factory_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/platform/api/domain"
)

func (e jobEnv) saveRoutineIn(
	t *testing.T,
	repoID, name string,
	interval int32,
) {
	t.Helper()
	_, err := e.tasks.SaveRoutine(context.Background(), &factoryv1.SaveRoutineRequest{
		Name: name, RepoId: repoID, Enabled: true, IntervalMinutes: interval,
	})
	require.NoError(t, err)
}

// dropRoutinesAndJobs empties what would hold the extra repos back from cleanRepos;
// it is registered after it, so it runs first.
func dropRoutinesAndJobs(t *testing.T) func() {
	return func() {
		for _, table := range []string{"jobs", "routines"} {
			_, err := testDB.Exec(context.Background(), "DELETE FROM factory."+table)
			require.NoError(t, err)
		}
	}
}

func routineIn(list []*factoryv1.Routine, repoID, name string) *factoryv1.Routine {
	for _, r := range list {
		if r.RepoId == repoID && r.Name == name {
			return r
		}
	}
	return nil
}

func TestTwoReposEachKeepTheirOwnRoutineOfTheSameName(t *testing.T) {
	env := routineEnv(t)
	t.Cleanup(func() { cleanRepos(t) })
	t.Cleanup(dropRoutinesAndJobs(t))
	own := seededRepoID(t)
	other := createRepo(t, repoClient(t), validRepo("per-repo-routine")).Id

	env.saveRoutineIn(t, own, "board-hygiene", 60)
	env.saveRoutineIn(t, other, "board-hygiene", 1440)
	env.saveRoutineIn(t, other, "board-hygiene", 720)

	list := env.routines(t)
	require.Len(t, list, 2)
	assert.EqualValues(t, 60, routineIn(list, own, "board-hygiene").IntervalMinutes)
	assert.EqualValues(t, 720, routineIn(list, other, "board-hygiene").IntervalMinutes)

	ran, err := env.tasks.RunRoutine(context.Background(),
		&factoryv1.RunRoutineRequest{Name: "board-hygiene", RepoId: other})
	require.NoError(t, err)
	assert.Equal(t, "board-hygiene", ran.Job.Routine)
	var inOther int
	require.NoError(t, testDB.QueryRow(context.Background(),
		`SELECT count(*) FROM factory.jobs WHERE repo_id = $1`, other).Scan(&inOther))
	assert.Equal(t, 1, inOther)
	_, err = env.tasks.RunRoutine(context.Background(),
		&factoryv1.RunRoutineRequest{Name: "board-hygiene", RepoId: own})
	require.NoError(t, err, "the other repo's open job doesn't block this one")

	_, err = env.tasks.DeleteRoutine(context.Background(),
		&factoryv1.DeleteRoutineRequest{Name: "board-hygiene", RepoId: other})
	require.NoError(t, err)
	list = env.routines(t)
	require.Len(t, list, 1)
	assert.Equal(t, own, list[0].RepoId)
	require.NotNil(t, list[0].LastJob, "the surviving routine keeps its own job")
}

func TestAnAlertNamingARepoQueuesThatReposRoutine(t *testing.T) {
	env, _, _ := alertEnv(t)
	t.Cleanup(func() { cleanRepos(t) })
	t.Cleanup(dropRoutinesAndJobs(t))
	own := seededRepoID(t)
	other := createRepo(t, repoClient(t), validRepo("alert-repo")).Id
	env.saveRoutineIn(t, other, "nightly-maintenance-sweep", 0)

	body := func(repo string) string {
		out, err := json.Marshal(map[string]any{
			"routine": "nightly-maintenance-sweep", "rule": "r", "fingerprint": "f",
			"severity": "warning", "repo": repo,
		})
		require.NoError(t, err)
		return string(out)
	}
	repoOf := func() string {
		var id string
		require.NoError(t, testDB.QueryRow(context.Background(),
			`SELECT repo_id::text FROM factory.jobs WHERE alert_key <> ''`).Scan(&id))
		return id
	}

	assert.Equal(t, http.StatusAccepted, fire(t, env, body("acme/does-not-exist")))
	n, _ := alertJobs(t)
	assert.Zero(t, n, "an unknown repo is ignored")

	assert.Equal(t, http.StatusAccepted, fire(t, env, body(other)))
	n, _ = alertJobs(t)
	require.Equal(t, 1, n)
	assert.Equal(t, other, repoOf())

	_, err := testDB.Exec(context.Background(), "DELETE FROM factory.jobs")
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, fire(t, env, body("")))
	n, _ = alertJobs(t)
	require.Equal(t, 1, n, "no repo means the default one")
	assert.Equal(t, own, repoOf())

	_, err = testDB.Exec(context.Background(), "DELETE FROM factory.jobs")
	require.NoError(t, err)
	labelled := `{"status":"firing","alerts":[{"status":"firing","fingerprint":"g",` +
		`"labels":{"routine":"nightly-maintenance-sweep","alertname":"A",` +
		`"repo":"xdoubleu/tools.xdoubleu.com"}}]}`
	assert.Equal(t, http.StatusAccepted, fire(t, env, labelled))
	n, _ = alertJobs(t)
	require.Equal(t, 1, n, "a repo label as owner/name")
	assert.Equal(t, own, repoOf())
}

func TestRoutineActionsNeedTheRepoOfTheRoutine(t *testing.T) {
	env := routineEnv(t)
	env.saveRoutine(t, "noop", false, 0)
	ctx := context.Background()

	_, err := env.tasks.RunRoutine(ctx, &factoryv1.RunRoutineRequest{Name: "noop"})
	assert.Equal(t, connect.CodeInvalidArgument, code(err))
	_, err = env.tasks.StopRoutine(ctx, &factoryv1.StopRoutineRequest{Name: "noop"})
	assert.Equal(t, connect.CodeInvalidArgument, code(err))
	_, err = env.tasks.DeleteRoutine(ctx, &factoryv1.DeleteRoutineRequest{Name: "noop"})
	assert.Equal(t, connect.CodeInvalidArgument, code(err))

	session := mcpSessionAs(t, asUser(domain.RoleAgent))
	for _, tool := range []string{"factory_run_routine", "factory_delete_routine"} {
		_, err = callTool(t, session, tool,
			map[string]any{"name": "noop", "repo_id": "not-an-id"})
		require.Error(t, err, tool)
	}
	require.Len(t, env.routines(t), 1)
}
