package jobloop_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoopReturnsWhenItsContextIsAlreadyDone(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writes("ok", 0))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.NoError(t, env.runner.Loop(ctx))
}

func TestAJobWhoseOutcomeDirectoryCannotBeMadeFails(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writes("ok", 0), newJob())
	// A clone that leaves a file where the outcome directory goes.
	env.runner.Git.Run = func(
		_ context.Context, _ string, args ...string,
	) ([]byte, error) {
		if args[0] == "rev-parse" {
			return nil, exec.Command("false").Run()
		}
		if args[0] == "checkout" {
			path := filepath.Join(env.dir, "jobs", jobID, "outcome")
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				return nil, err
			}
		}
		return nil, nil
	}
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	got := env.api.done()[0]
	assert.False(t, got.succeeded)
	assert.Contains(t, got.outcome, "outcome directory")
	assert.Empty(t, env.sandbox.specs)
}
