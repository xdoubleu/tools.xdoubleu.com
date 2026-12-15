//go:build openshell

package vm_test

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/vm"
)

// TestLiveOpenShellRepoDevShell builds this repo's flake dev shell in a sandbox that
// reaches the network only through the host proxy and the policy's fetch hosts.
func TestLiveOpenShellRepoDevShell(t *testing.T) {
	box := liveOpenShell(t)
	box.Image = "wardcase:dev"
	if image := os.Getenv("WARDCASE_LIVE_IMAGE"); image != "" {
		box.Image = image
	}
	for _, h := range []string{"cache.nixos.org", "github.com", "codeload.github.com",
		"tarballs.nixos.org", "objects.githubusercontent.com", "raw.githubusercontent.com"} {
		box.Egress = append(box.Egress, vm.EgressRule{Host: h, Port: 443,
			Binaries: []string{"/**"}})
	}
	proxy, err := vm.NewEgressProxy(vm.EgressConfig{ //nolint:exhaustruct // x
		Credentials: []vm.CredentialRoute{vm.HostGitRoute()},
		Log:         slog.New(slog.NewTextHandler(os.Stderr, nil)),
	})
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	spec := hostDirs(t)
	remote := "https://github.com/xdoubleu/tools.xdoubleu.com.git"
	for _, a := range [][]string{{"init", "-q", "-b", "main"}, {"remote", "add", "origin", remote},
		{"fetch", "-q", "--depth=1", "origin", "main"}, {"checkout", "-q", "-B", "dsh", "FETCH_HEAD"}} {
		out, e := exec.Command("git", append([]string{"-C", spec.CloneDir}, a...)...).CombinedOutput()
		require.NoError(t, e, string(out))
	}
	spec.Proxy = proxy
	spec.Env = map[string]string{vm.EnvRepoURL: remote, vm.EnvBranch: "dsh",
		vm.EnvBase: "main", "WARDCASE_RUN": "ds"}
	s, err := box.Open(ctx, spec)
	require.NoError(t, err)
	defer s.Close()
	var log bytes.Buffer
	code, err := s.Exec(ctx, []string{"sh", "-c", "go version && which protoc-gen-connect-go gremlins"}, "", &log)
	t.Log(log.String())
	require.NoError(t, err)
	require.Zero(t, code)
}
