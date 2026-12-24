package factory_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClaimTakesUnblockJobsBeforeTaskJobsThenOldestFirst(t *testing.T) {
	env := browserJobEnv(t)
	ctx := context.Background()
	_, err := testDB.Exec(ctx, "DELETE FROM factory.jobs")
	require.NoError(t, err)

	// The plain task's job is the oldest; the unblock jobs were queued later.
	plain := env.run(t, env.newTask(t, "plain").Id)
	conflict := env.run(t, env.newTask(t, "conflict").Id)
	limited := env.run(t, env.newTask(t, "limited").Id)
	repair := env.run(t, env.newTask(t, "repair").Id)
	later := env.run(t, env.newTask(t, "later").Id)

	_, err = testDB.Exec(ctx,
		`UPDATE factory.jobs SET created_by = 'system:conflict' WHERE id = $1`, conflict.Id)
	require.NoError(t, err)
	_, err = testDB.Exec(ctx,
		`UPDATE factory.jobs SET created_by = 'system:limit-requeue' WHERE id = $1`,
		limited.Id)
	require.NoError(t, err)
	_, err = testDB.Exec(ctx, `
		UPDATE factory.jobs SET routine = 'red-pr-repair', task_id = NULL
		WHERE id = $1`, repair.Id)
	require.NoError(t, err)
	_, err = testDB.Exec(ctx,
		`UPDATE factory.jobs SET created_at = now() + interval '1 hour' WHERE id = $1`,
		repair.Id)
	require.NoError(t, err)

	var order []string
	for range 5 {
		job := env.claimUpTo(t, 10)
		require.NotNil(t, job)
		order = append(order, job.Id)
	}
	assert.Equal(t,
		[]string{conflict.Id, limited.Id, repair.Id, plain.Id, later.Id}, order)
}
