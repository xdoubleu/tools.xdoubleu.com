package factory_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
)

func TestTheBoardNamesEachTaskJobByTheTasksBoardID(t *testing.T) {
	env := newJobEnv(t, true, "browser")
	running := env.newTask(t, "running")
	env.run(t, running.Id)
	require.NotNil(t, env.claim(t))
	queued := env.newTask(t, "queued")
	env.run(t, queued.Id)

	list, err := env.tasks.ListTasks(context.Background(), &factoryv1.ListTasksRequest{})
	require.NoError(t, err)

	states := map[string]string{}
	for _, j := range list.TaskJobs {
		states[j.TaskId] = j.State
	}
	assert.Equal(t, map[string]string{running.Id: "running", queued.Id: "queued"}, states)
}
