//go:build openshell

package vm_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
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
