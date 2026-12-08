package ward

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHostPathAddsTheLoginShellsDirsAfterTheProcessOwn(t *testing.T) {
	orig := loginShellPath
	t.Cleanup(func() { loginShellPath = orig })
	loginShellPath = func() string { return "/shell/bin:/usr/bin" }

	got := buildHostPath("/usr/bin:/bin", "nobody")

	assert.Contains(t, got, "/usr/bin:/bin:/shell/bin")
}

func TestLookInFindsAnExecutableOnThePath(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "gh")
	require.NoError(t, os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755))

	got, err := lookIn("gh", "/nonexistent:"+dir)

	require.NoError(t, err)
	assert.Equal(t, bin, got)
}

func TestLookInNamesThePathSearchedWhenTheCLIIsMissing(t *testing.T) {
	_, err := lookIn("gh", "/nonexistent:/also/not")

	require.ErrorIs(t, err, ErrCLINotFound)
	assert.Contains(t, err.Error(), "/nonexistent:/also/not")
}

func TestExecRunReportsAMissingCLIAsNotFound(t *testing.T) {
	_, err := execRun(t.Context(), "wardcase-no-such-cli-xyz")

	require.ErrorIs(t, err, ErrCLINotFound)
}

func TestExecRunRunsACLIFoundOnTheHostPath(t *testing.T) {
	out, err := execRun(t.Context(), "sh", "-c", "printf hi")

	require.NoError(t, err)
	assert.Equal(t, "hi", out)
}

func TestHostGHWithoutGHFails(t *testing.T) {
	origShell, origDirs := loginShellPath, knownBinDirs
	t.Cleanup(func() { loginShellPath, knownBinDirs = origShell, origDirs })
	loginShellPath = func() string { return "" }
	knownBinDirs = func(string, string) []string { return nil }
	t.Setenv("PATH", t.TempDir())

	_, err := HostGH(t.Context(), t.TempDir(), "pr")

	require.ErrorIs(t, err, ErrCLINotFound)
}
