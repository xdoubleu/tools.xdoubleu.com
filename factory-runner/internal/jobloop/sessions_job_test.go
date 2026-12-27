package jobloop_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// jobSessionDirs makes a session directory for each name under the env's data dir.
func jobSessionDirs(t *testing.T, env *jobEnv, names ...string) string {
	t.Helper()
	root := filepath.Join(env.dir, "sessions")
	for _, name := range names {
		require.NoError(t, os.MkdirAll(filepath.Join(root, name, "projects"), 0o755))
	}
	return root
}

func TestSessionsAreCleanedAfterEachJob(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writes("ok", 0), newJob())
	root := jobSessionDirs(t, env, doneTask)
	env.api.finished = []string{doneTask}

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	assert.NoDirExists(t, filepath.Join(root, doneTask))
	assert.DirExists(t, filepath.Join(root, taskID), "the job's own task is not finished")
}
