package openshelltest_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/internal/openshell"
	pb "tools.xdoubleu.com/wardcase/internal/openshell/gen/openshellv1"
	"tools.xdoubleu.com/wardcase/internal/openshell/openshelltest"
)

func TestGatewayLifecycle(t *testing.T) {
	c, gw := openshelltest.Start(t)
	ctx := context.Background()

	_, err := c.Health(ctx)
	require.NoError(t, err)
	require.NoError(t, c.Create(ctx, "a", &pb.SandboxSpec{}))

	var out, errb bytes.Buffer
	code, err := c.Exec(ctx, "a", openshell.ExecRequest{
		Command: []string{"x"}, Workdir: "", Env: nil, Stdin: "", Timeout: 0,
	}, &out, &errb)
	require.NoError(t, err)
	assert.Equal(t, openshelltest.DefaultExitCode, code)

	gw.ExitCode = 0
	code, err = c.Exec(ctx, "a", openshell.ExecRequest{
		Command: []string{"x"}, Workdir: "", Env: nil, Stdin: "", Timeout: 0,
	}, &out, &errb)
	require.NoError(t, err)
	assert.Zero(t, code)

	require.NoError(t, c.Delete(ctx, "a"))
	assert.Equal(t, []string{"a"}, gw.Deleted)
}

func TestGatewayFailures(t *testing.T) {
	c, gw := openshelltest.Start(t)
	ctx := context.Background()

	for _, name := range []string{"refused", "bad", "gone"} {
		require.Error(t, c.Create(ctx, name, &pb.SandboxSpec{}), name)
	}
	gw.Failing = true
	require.Error(t, c.Create(ctx, "any", &pb.SandboxSpec{}))

	var out bytes.Buffer
	for _, name := range []string{"broken", "noexit"} {
		_, err := c.Exec(ctx, name, openshell.ExecRequest{
			Command: []string{"x"}, Workdir: "", Env: nil, Stdin: "", Timeout: 0,
		}, &out, &out)
		require.Error(t, err, name)
	}
}
