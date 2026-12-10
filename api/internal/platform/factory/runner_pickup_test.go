package factory_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
)

func seededRepoSlug(t *testing.T) string {
	t.Helper()
	var slug string
	require.NoError(t, testDB.QueryRow(context.Background(),
		`SELECT owner || '/' || name FROM factory.repos WHERE id = $1`,
		seededRepoID(t)).Scan(&slug))
	return slug
}

func (e jobEnv) comments(t *testing.T, taskID string) []string {
	t.Helper()
	var out []string
	for _, c := range e.task(t, taskID).Comments {
		out = append(out, c.Body)
	}
	return out
}

func TestHeartbeatStoresAndClearsWhyJobsAreOff(t *testing.T) {
	env := browserJobEnv(t)
	jobsOff := func() string {
		var got string
		require.NoError(t, testDB.QueryRow(context.Background(),
			`SELECT jobs_off FROM factory.runners WHERE revoked_at IS NULL`).Scan(&got))
		return got
	}
	_, err := env.runner.Heartbeat(bearer(env.token), &factoryv1.HeartbeatRequest{
		JobsOff: "container 0.1 unsupported",
	})
	require.NoError(t, err)
	assert.Equal(t, "container 0.1 unsupported", jobsOff())

	_, err = env.runner.Heartbeat(bearer(env.token), &factoryv1.HeartbeatRequest{})
	require.NoError(t, err)
	assert.Empty(t, jobsOff())
}

func TestAReadyTaskOfARepoWithAutoPickupOffGetsAComment(t *testing.T) {
	env := browserJobEnv(t)
	autoPickup(t, false)
	task := env.newTask(t, "off")
	env.ready(t, task.Id)

	assert.Nil(t, env.claim(t))
	assert.Nil(t, env.claim(t))
	comments := env.comments(t, task.Id)
	require.Len(t, comments, 1)
	assert.Contains(t, comments[0], "auto pickup is off for "+seededRepoSlug(t))

	_, err := testDB.Exec(context.Background(),
		`UPDATE factory.repos SET auto_pickup = true WHERE id = $1`, seededRepoID(t))
	require.NoError(t, err)
	require.Eventually(t, func() bool { return env.claim(t) != nil },
		5*time.Second, 50*time.Millisecond)
}

// withoutPickupNotes drops the comments auto pickup leaves on a Ready task it
// passes over, for tests that count the comments of another feature.
func withoutPickupNotes(all []*factoryv1.Comment) []*factoryv1.Comment {
	var out []*factoryv1.Comment
	for _, c := range all {
		if c.Author != "system:auto-pickup" {
			out = append(out, c)
		}
	}
	return out
}
