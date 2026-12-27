package jobloop_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

const leakedSecret = "sk-ant-oat01-not-a-real-secret"

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git",
		append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com",
			"-c", "init.defaultBranch=main", "-c", "protocol.file.allow=always",
			"-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

// inspectEnv is a mirror on main and a clone of it, so Inspect can review work
// done in the clone.
type inspectEnv struct {
	g     *jobloop.Git
	clone string
}

func newInspectEnv(t *testing.T) *inspectEnv {
	t.Helper()
	dir := t.TempDir()
	seed := filepath.Join(dir, "seed")
	require.NoError(t, os.MkdirAll(seed, 0o755))
	gitIn(t, seed, "init", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(seed, "a.txt"), []byte("a"), 0o644))
	gitIn(t, seed, "add", ".")
	gitIn(t, seed, "commit", "-m", "seed")
	mirror := filepath.Join(dir, "mirrors", "o", "n.git")
	require.NoError(t, os.MkdirAll(filepath.Dir(mirror), 0o755))
	gitIn(t, dir, "clone", "--mirror", seed, mirror)
	clone := filepath.Join(dir, "clone")
	gitIn(t, dir, "clone", "-b", "main", seed, clone)
	gitIn(t, clone, "switch", "-c", "agent/t1-x")
	g := &jobloop.Git{Dir: dir, RemoteURL: nil, Run: nil, RunWithEnv: nil}
	return &inspectEnv{g: g, clone: clone}
}

func (e *inspectEnv) commit(t *testing.T, name, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(e.clone, name), []byte(content), 0o644))
	gitIn(t, e.clone, "add", ".")
	gitIn(t, e.clone, "commit", "-m", "work")
}

func (e *inspectEnv) inspect(t *testing.T, since string, secrets ...string) (
	*jobloop.Reviewed, error,
) {
	t.Helper()
	return e.g.Inspect(
		context.Background(), "o", "n", "main", "agent/t1-x", "job1", e.clone, since, secrets,
	)
}

func TestInspectHandsBackTheReviewedBranch(t *testing.T) {
	t.Parallel()
	e := newInspectEnv(t)
	e.commit(t, "b.txt", "b")

	reviewed, err := e.inspect(t, "")
	require.NoError(t, err)
	defer reviewed.Close()

	assert.NotEmpty(t, reviewed.Head(context.Background()))
	assert.Equal(t, "agent/t1-x", reviewed.Branch())
	out, err := reviewed.Exec(context.Background(), "rev-parse", "--is-bare-repository")
	require.NoError(t, err)
	assert.Equal(t, "true\n", string(out))
	out, err = reviewed.ExecEnv(
		context.Background(), []string{"GIT_AUTHOR_NAME=zed"}, "var", "GIT_AUTHOR_IDENT",
	)
	require.NoError(t, err)
	assert.Contains(t, string(out), "zed")
}

func TestInspectRefusesNoCommitsOrNoNetChange(t *testing.T) {
	t.Parallel()
	e := newInspectEnv(t)
	_, err := e.inspect(t, "")
	require.ErrorIs(t, err, jobloop.ErrHostCheck)
	assert.Contains(t, err.Error(), jobloop.NoCommitsWhy)

	gitIn(t, e.clone, "commit", "--allow-empty", "-m", "nothing")
	_, err = e.inspect(t, "")
	require.ErrorIs(t, err, jobloop.ErrHostCheck)
	assert.Contains(t, err.Error(), "change nothing")
}

func TestInspectRefusesASecretInTheWorkEvenWhenRemoved(t *testing.T) {
	t.Parallel()
	e := newInspectEnv(t)
	e.commit(t, "b.txt", leakedSecret)
	e.commit(t, "b.txt", "clean")

	_, err := e.inspect(t, "", leakedSecret, "short")
	require.ErrorIs(t, err, jobloop.ErrHostCheck)
	assert.Contains(t, err.Error(), "a credential value appears in commit")
	assert.NotContains(t, err.Error(), leakedSecret)

	_, err = e.inspect(t, "", "short")
	require.NoError(t, err, "too short to search for")
}

func TestInspectRefusesASecretInACommitMessage(t *testing.T) {
	t.Parallel()
	e := newInspectEnv(t)
	e.commit(t, "b.txt", "b")
	gitIn(t, e.clone, "commit", "--allow-empty", "-m", "uses "+leakedSecret)

	_, err := e.inspect(t, "", leakedSecret)
	require.ErrorIs(t, err, jobloop.ErrHostCheck)
	assert.Contains(t, err.Error(), "commit message or author")
}

func TestInspectWithSinceChecksOnlyTheJobsCommits(t *testing.T) {
	t.Parallel()
	e := newInspectEnv(t)
	e.commit(t, "b.txt", "b")
	since := revParse(t, e.clone)
	e.commit(t, "c.txt", "c")

	reviewed, err := e.inspect(t, since)
	require.NoError(t, err)
	reviewed.Close()

	// A resume that added nothing is judged on the branch's earlier work.
	e2 := newInspectEnv(t)
	e2.commit(t, "b.txt", "b")
	reviewed, err = e2.inspect(t, revParse(t, e2.clone))
	require.NoError(t, err)
	reviewed.Close()

	// A branch rebuilt away from where the job began is refused.
	gitIn(t, e.clone, "reset", "--hard", "main")
	e.commit(t, "d.txt", "d")
	_, err = e.inspect(t, since)
	require.ErrorIs(t, err, jobloop.ErrHostCheck)
	assert.Contains(t, err.Error(), "no longer builds")
}

func revParse(t *testing.T, dir string) string {
	return gitIn(t, dir, "rev-parse", "HEAD")
}

func TestInspectRefusesACloneWhoseGitDirIsNotPlain(t *testing.T) {
	t.Parallel()
	e := newInspectEnv(t)
	e.commit(t, "b.txt", "b")
	alt := filepath.Join(e.clone, ".git", "objects", "info", "alternates")
	require.NoError(t, os.WriteFile(alt, []byte("/elsewhere"), 0o644))
	_, err := e.inspect(t, "")
	require.ErrorIs(t, err, jobloop.ErrHostCheck)

	require.NoError(t, os.RemoveAll(filepath.Join(e.clone, ".git")))
	_, err = e.inspect(t, "")
	require.ErrorIs(t, err, jobloop.ErrHostCheck)
}

func TestInspectRefusesABranchTheCloneLacks(t *testing.T) {
	t.Parallel()
	e := newInspectEnv(t)
	_, err := e.g.Inspect(
		context.Background(), "o", "n", "main", "agent/missing", "job1", e.clone, "", nil,
	)
	require.ErrorIs(t, err, jobloop.ErrHostCheck)
}
