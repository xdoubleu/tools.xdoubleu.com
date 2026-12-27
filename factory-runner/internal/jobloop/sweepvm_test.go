package jobloop_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoopSweepsLeakedVMsBeforeItsFirstClaim(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writes("ok", 0))
	var sweeps atomic.Int32
	env.runner.SweepVMs = func(context.Context) []string {
		sweeps.Add(1)
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.NoError(t, env.runner.Loop(ctx))
	assert.Equal(t, int32(1), sweeps.Load(), "the boot sweep ran")
}

func TestAClaimSweepsLeakedVMsFirst(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writes("Did it.\nPR title: Fix it", 0), newJob())
	var sweeps atomic.Int32
	env.runner.SweepVMs = func(context.Context) []string {
		sweeps.Add(1)
		return []string{"wardcase-stale"}
	}
	ran, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.True(t, ran)
	assert.GreaterOrEqual(t, sweeps.Load(), int32(1), "swept before claiming")
}
