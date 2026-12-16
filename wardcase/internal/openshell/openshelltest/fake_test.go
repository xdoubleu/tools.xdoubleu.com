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

func TestGatewayKeepsProvidersAndProfiles(t *testing.T) {
	c, gw := openshelltest.Start(t)
	ctx := context.Background()

	require.NoError(t, c.CreateProvider(ctx, openshell.ProviderSpec{
		Name: "p", Type: "t", CustomProfile: false, Credentials: map[string]string{"K": "1"},
	}))
	require.Error(t, c.CreateProvider(ctx, openshell.ProviderSpec{
		Name: "wco-refused-1", Type: "t", CustomProfile: false, Credentials: nil,
	}))
	require.NoError(t, c.UpdateProviderCredentials(ctx, "p", map[string]string{"K": "2"}))
	assert.Equal(t, "2", gw.Providers["p"].GetCredentials()["K"])
	require.Error(t, c.UpdateProviderCredentials(ctx, "nope", nil))
	require.NoError(t, c.DeleteProvider(ctx, "p"))
	assert.Empty(t, gw.Providers)

	require.NoError(t, c.ImportProfile(ctx, &pb.ProviderProfile{Id: "x"}))
	assert.Len(t, gw.Profiles, 1)
	gw.ProfileExists = true
	require.NoError(t, c.ImportProfile(ctx, &pb.ProviderProfile{Id: "x"}))
	assert.Len(t, gw.Profiles, 1, "a stored profile is left as it is")
}

func TestGatewayCanRefuseAProfileWithItsReasons(t *testing.T) {
	c, gw := openshelltest.Start(t)
	gw.ProfileRefused = "header_name is required"

	err := c.ImportProfile(context.Background(), &pb.ProviderProfile{Id: "x"})

	require.ErrorContains(t, err, "header_name is required")
	assert.Empty(t, gw.Profiles)
}

func TestGatewayListsSandboxesInPages(t *testing.T) {
	c, gw := openshelltest.Start(t)
	ctx := context.Background()

	names, err := c.List(ctx)
	require.NoError(t, err)
	assert.Empty(t, names)

	gw.Listed = []string{"a", "b", "c"}
	names, err = c.List(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b", "c"}, names)
}

func TestGatewayFailsStartsThenComesUp(t *testing.T) {
	c, gw := openshelltest.Start(t)
	gw.FailStarts = 1
	gw.FailReason = "no room"
	err := c.Create(context.Background(), "a", &pb.SandboxSpec{})
	require.ErrorContains(t, err, "no room")
	require.NoError(t, c.Create(context.Background(), "b", &pb.SandboxSpec{}))
}
