//go:build openshell

package openshell_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	pb "tools.xdoubleu.com/wardcase/internal/openshell/gen/openshellv1"
	"tools.xdoubleu.com/wardcase/internal/openshell/gen/sandboxv1"

	"tools.xdoubleu.com/wardcase/internal/openshell"
)

// TestLiveSandbox needs the runner's gateway: `go test -tags openshell`.
func TestLiveSandbox(t *testing.T) {
	dir, err := openshell.MTLSDir("openshell")
	require.NoError(t, err)
	c, err := openshell.Dial(openshell.DefaultEndpoint, dir)
	require.NoError(t, err)
	defer c.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	_, err = c.Health(ctx)
	require.NoError(t, err)

	name := "wardcase-live-test"
	require.NoError(t, c.Create(ctx, name, &pb.SandboxSpec{
		Template: &pb.SandboxTemplate{Image: "alpine:latest"},
		Policy: &sandboxv1.SandboxPolicy{
			Version: 1,
			Filesystem: &sandboxv1.FilesystemPolicy{
				IncludeWorkdir: true,
				ReadOnly:       []string{"/bin", "/usr", "/lib", "/proc", "/dev/urandom", "/etc"},
				ReadWrite:      []string{"/sandbox", "/tmp", "/dev/null"},
			},
			Landlock: &sandboxv1.LandlockPolicy{Compatibility: "best_effort"},
		},
	}))
	defer func() { _ = c.Delete(context.Background(), name) }()

	var out, errb bytes.Buffer
	code, err := c.Exec(ctx, name, openshell.ExecRequest{
		Command: []string{"sh", "-c", "echo hi; cat"}, Stdin: "from stdin",
	}, &out, &errb)
	require.NoError(t, err)
	require.Zero(t, code, errb.String())
	require.Equal(t, "hi\nfrom stdin", out.String())
}
