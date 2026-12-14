//go:build openshell

package vm_test

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/internal/openshell"
	"tools.xdoubleu.com/wardcase/vm"
)

func liveOpenShell(t *testing.T) *vm.OpenShellSandbox {
	t.Helper()
	dir, err := openshell.MTLSDir("openshell")
	require.NoError(t, err)
	c, err := openshell.Dial(openshell.DefaultEndpoint, dir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })
	return &vm.OpenShellSandbox{Client: c, Image: "alpine:latest"}
}

// hostDirs makes the clone, outcome and session dirs under $HOME, which Colima
// shares with its VM.
func hostDirs(t *testing.T) vm.SandboxSpec {
	t.Helper()
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	root, err := os.MkdirTemp(home, ".wardcase-openshell-test-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	spec := vm.SandboxSpec{
		CloneDir:   filepath.Join(root, "clone"),
		OutcomeDir: filepath.Join(root, "outcome"),
		SessionDir: filepath.Join(root, "session"),
	}
	for _, d := range []string{spec.CloneDir, spec.OutcomeDir, spec.SessionDir} {
		require.NoError(t, os.Mkdir(d, 0o777))
		require.NoError(t, os.Chmod(d, 0o777))
	}
	return spec
}

// liveClone makes spec's clone a shallow checkout of the repo's main on a new
// branch and points the spec's remote at GitHub.
func liveClone(t *testing.T, spec *vm.SandboxSpec, branch string) {
	t.Helper()
	run := func(args ...string) {
		out, err := exec.Command("git", append([]string{"-C", spec.CloneDir}, args...)...).CombinedOutput()
		require.NoError(t, err, string(out))
	}
	remote := "https://github.com/xdoubleu/tools.xdoubleu.com.git"
	run("init", "-q", "-b", "main")
	run("remote", "add", "origin", remote)
	run("fetch", "-q", "--depth=1", "origin", "main")
	run("checkout", "-q", "-B", branch, "FETCH_HEAD")
	spec.Env = map[string]string{
		vm.EnvRepoURL: remote, vm.EnvBranch: branch, vm.EnvBase: "main",
	}
}

// TestLiveOpenShellParallel runs two jobs at once, each writing to its own mounts.
func TestLiveOpenShellParallel(t *testing.T) {
	box := liveOpenShell(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	var wg sync.WaitGroup
	for i := range 2 {
		spec := hostDirs(t)
		spec.Env = map[string]string{"WARDCASE_RUN": "live" + strconv.Itoa(i), "FOO": "bar"}
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, err := box.Open(ctx, spec)
			if !noErr(t, err) {
				return
			}
			defer s.Close()
			var log bytes.Buffer
			code, err := s.Exec(ctx, []string{
				"sh", "-c", "echo $FOO > /outcome/outcome.md; echo hi > /work/f; cat",
			}, "stdin", &log)
			noErr(t, err)
			require.Zero(t, code, log.String())
			require.Equal(t, "stdin", log.String())
			got, err := os.ReadFile(filepath.Join(spec.OutcomeDir, "outcome.md"))
			require.NoError(t, err)
			require.Equal(t, "bar\n", string(got))
			_, err = os.Stat(filepath.Join(spec.CloneDir, "f"))
			require.NoError(t, err)
		}()
	}
	wg.Wait()
}

func noErr(t *testing.T, err error) bool {
	t.Helper()
	require.NoError(t, err)
	return err == nil
}

// TestLiveOpenShellSyncsAJobBack clones the remote inside a sandbox with no host
// mount, commits there and finds the commit, an edit and the outcome on the host.
func TestLiveOpenShellSyncsAJobBack(t *testing.T) {
	box := liveOpenShell(t)
	box.Image = "wardcase:dev"
	box.Providers = []string{"gh"}
	for _, h := range []string{"github.com", "api.github.com"} {
		box.Egress = append(box.Egress, vm.EgressRule{Host: h, Port: 443, Inspect: true,
			Binaries: []string{"/**"}})
	}
	for _, h := range []string{"cache.nixos.org", "codeload.github.com"} {
		box.Egress = append(box.Egress, vm.EgressRule{Host: h, Port: 443,
			Binaries: []string{"/**"}})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	spec := hostDirs(t)
	run := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		return strings.TrimSpace(string(out))
	}
	remote := "https://github.com/octocat/Hello-World.git"
	run(spec.CloneDir, "init", "-q", "-b", "main")
	run(spec.CloneDir, "remote", "add", "origin", remote)
	run(spec.CloneDir, "fetch", "-q", "--depth=1", "origin", "master")
	run(spec.CloneDir, "checkout", "-q", "-B", "livesync", "FETCH_HEAD")
	spec.Env = map[string]string{
		vm.EnvRepoURL: remote, vm.EnvBranch: "livesync", vm.EnvBase: "master",
	}
	spec.Env["WARDCASE_RUN"] = "sy"

	s, err := box.Open(ctx, spec)
	require.NoError(t, err)
	defer s.Close()
	var log bytes.Buffer
	code, err := s.Exec(ctx, []string{"sh", "-c",
		"git config user.email t@t && git config user.name t && " +
			"echo committed > c.txt && git add c.txt && git commit -qm c && " +
			"echo edited >> README.md && echo done > /outcome/outcome.md"}, "", &log)
	require.NoError(t, err)
	require.Zero(t, code, log.String())

	require.Equal(t, "c.txt", run(spec.CloneDir, "show", "--name-only", "--format=", "HEAD"))
	got, err := os.ReadFile(filepath.Join(spec.CloneDir, "README.md"))
	require.NoError(t, err)
	require.Contains(t, string(got), "edited")
	out, err := os.ReadFile(filepath.Join(spec.OutcomeDir, "outcome.md"))
	require.NoError(t, err)
	require.Equal(t, "done\n", string(out))
}

// TestLiveOpenShellNixDevShell builds a flake's dev shell in a sandbox whose /nix
// is its own: nothing of a store is mounted from the host.
func TestLiveOpenShellNixDevShell(t *testing.T) {
	box := liveOpenShell(t)
	box.Image = "wardcase:dev"
	box.Providers = []string{"gh"}
	for _, h := range []string{"github.com", "api.github.com"} {
		box.Egress = append(box.Egress, vm.EgressRule{Host: h, Port: 443, Inspect: true,
			Binaries: []string{"/**"}})
	}
	for _, h := range []string{
		"cache.nixos.org", "codeload.github.com", "channels.nixos.org", "releases.nixos.org",
	} {
		box.Egress = append(box.Egress, vm.EgressRule{Host: h, Port: 443, Inspect: true,
			Binaries: []string{"/**"}})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()

	spec := hostDirs(t)
	liveClone(t, &spec, "livenix")
	spec.Env = map[string]string{"WARDCASE_RUN": "nx"}
	flake := `{
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-25.05";
  outputs = { self, nixpkgs }: {
    devShells.aarch64-linux.default =
      nixpkgs.legacyPackages.aarch64-linux.mkShell { packages = [ nixpkgs.legacyPackages.aarch64-linux.jq ]; };
  };
}
`
	require.NoError(t, os.WriteFile(filepath.Join(spec.CloneDir, "flake.nix"), []byte(flake), 0o666))
	for _, args := range [][]string{
		{"add", "flake.nix"},
		{"-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "flake"},
	} {
		out, gitErr := exec.Command("git", append([]string{"-C", spec.CloneDir}, args...)...).CombinedOutput()
		require.NoError(t, gitErr, string(out))
	}
	s, err := box.Open(ctx, spec)
	require.NoError(t, err)
	defer s.Close()
	var log bytes.Buffer
	code, err := s.Exec(ctx, []string{"sh", "-c", "jq --version"},
		"", &log)
	require.NoError(t, err)
	require.Zero(t, code, log.String())
	t.Log(log.String())
}

// TestLiveOpenShellClonesThroughTheProxyGitRoute clones a repo in a sandbox whose
// only way to GitHub is the host proxy's git route.
func TestLiveOpenShellClonesThroughTheProxyGitRoute(t *testing.T) {
	box := liveOpenShell(t)
	box.Image = "wardcase:dev"
	proxy, err := vm.NewEgressProxy(vm.EgressConfig{ //nolint:exhaustruct // the route only
		Credentials: []vm.CredentialRoute{vm.HostGitRoute()},
		Log:         slog.New(slog.NewTextHandler(os.Stderr, nil)),
	})
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	spec := hostDirs(t)
	run := func(args ...string) {
		out, runErr := exec.Command("git", append([]string{"-C", spec.CloneDir}, args...)...).CombinedOutput()
		require.NoError(t, runErr, string(out))
	}
	remote := "https://github.com/octocat/Hello-World.git"
	run("init", "-q", "-b", "main")
	run("remote", "add", "origin", remote)
	run("fetch", "-q", "--depth=1", "origin", "master")
	run("checkout", "-q", "-B", "viaproxy", "FETCH_HEAD")
	spec.Proxy = proxy
	spec.Env = map[string]string{
		vm.EnvRepoURL: remote, vm.EnvBranch: "viaproxy", vm.EnvBase: "master",
		"WARDCASE_RUN": "px",
	}

	s, err := box.Open(ctx, spec)
	require.NoError(t, err)
	defer s.Close()
	var log bytes.Buffer
	code, err := s.Exec(ctx, []string{"git", "log", "-1", "--format=%h"}, "", &log)
	require.NoError(t, err)
	require.Zero(t, code, log.String())
}
