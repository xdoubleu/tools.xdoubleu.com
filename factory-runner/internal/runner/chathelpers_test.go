package runner_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

const jobID = "11111111-2222-3333-4444-555555555555"

// gitIn runs git in dir with a fixed identity, failing the test on error.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git",
		append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com",
			"-c", "init.defaultBranch=main", "-c", "protocol.file.allow=always",
			"-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

// newRemote is a bare repo with one commit on main, standing in for GitHub.
func newRemote(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	work := filepath.Join(root, "work")
	require.NoError(t, os.MkdirAll(work, 0o755))
	gitIn(t, work, "init")
	require.NoError(t, os.WriteFile(filepath.Join(work, "README"), []byte("hi"), 0o644))
	gitIn(t, work, "add", ".")
	gitIn(t, work, "commit", "-m", "first")
	bare := filepath.Join(root, "remote.git")
	gitIn(t, root, "clone", "--bare", work, bare)
	return bare
}
