package jobloop_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

// failingGit fails its failAt-th call (1-based) and records every call's first
// argument.
func failingGit(dir string, failAt int, calls *[]string) *jobloop.Git {
	return &jobloop.Git{
		Dir:       dir,
		RemoteURL: func(string, string) string { return "https://example.com/o/n.git" },
		Run: func(_ context.Context, _ string, args ...string) ([]byte, error) {
			*calls = append(*calls, args[0])
			if len(*calls) == failAt {
				return []byte("boom"), errors.New("exit 128")
			}
			return nil, nil
		},
		RunWithEnv: nil,
	}
}

func TestCloneNamesTheGitStepThatFailed(t *testing.T) {
	t.Parallel()
	// First clone of a repo: mirror, clone, set-url, checkout.
	for step, want := range []string{"clone", "", "remote", "checkout"} {
		if want == "" {
			continue // a failed job clone is retried, see the rebuild tests
		}
		var calls []string
		g := failingGit(t.TempDir(), step+1, &calls)
		err := g.Clone(
			context.Background(),
			"o",
			"n",
			"main",
			"agent/x",
			filepath.Join(t.TempDir(), "d"),
		)
		require.Error(t, err, want)
		assert.Contains(t, err.Error(), "git "+want)
		assert.Contains(t, err.Error(), "boom")
		assert.Len(t, calls, step+1, "it stops at the first failure")
	}
}

func TestCloneUpdatesAnExistingMirrorFirst(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "mirrors", "o", "n.git"), 0o755))

	var calls []string
	g := failingGit(dir, 0, &calls)
	require.NoError(t, g.Clone(context.Background(), "o", "n", "main", "agent/x",
		filepath.Join(t.TempDir(), "d")))
	assert.Equal(t, []string{"remote", "clone", "remote", "checkout"}, calls)

	// A mirror that can't be updated is cloned afresh, once.
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "mirrors", "o", "n.git"), 0o755))
	calls = nil
	g = failingGit(dir, 1, &calls)
	require.NoError(t, g.Clone(context.Background(), "o", "n", "main", "agent/x",
		filepath.Join(t.TempDir(), "d")))
	assert.Equal(t, []string{"remote", "clone", "clone", "remote", "checkout"}, calls)
}

func TestCloneCannotCreateItsDirectories(t *testing.T) {
	t.Parallel()
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))
	var calls []string

	// The mirror directory is under a file.
	g := failingGit(blocker, 0, &calls)
	require.Error(t, g.Clone(context.Background(), "o", "n", "main", "agent/x",
		filepath.Join(t.TempDir(), "d")))
	assert.Empty(t, calls)

	// The job directory is under a file.
	g = failingGit(t.TempDir(), 0, &calls)
	require.Error(t, g.Clone(context.Background(), "o", "n", "main", "agent/x",
		filepath.Join(blocker, "d")))
}

func TestRestoreNamesTheGitStepThatFailed(t *testing.T) {
	t.Parallel()
	// A mirror that is already there: update, clone, set-url, rev-parse.
	for step, want := range []string{"remote", "clone", "remote", "rev-parse"} {
		dir := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "mirrors", "o", "n.git"), 0o755))
		var calls []string
		g := failingGit(dir, step+1, &calls)
		// Updating the mirror failing falls back to cloning it afresh, which is a
		// further call; only the later steps are asserted by name.
		_, err := g.Restore(
			context.Background(), "o", "n", "agent/x", filepath.Join(t.TempDir(), "d"),
		)
		if step <= 1 {
			require.NoError(t, err, "a failed update or clone is retried")
			continue
		}
		require.Error(t, err, want)
		assert.Contains(t, err.Error(), "git "+want)
	}
}

func TestRestoreReturnsTheBranchTip(t *testing.T) {
	t.Parallel()
	g := &jobloop.Git{
		Dir:       t.TempDir(),
		RemoteURL: func(string, string) string { return "https://example.com/o/n.git" },
		Run: func(_ context.Context, _ string, args ...string) ([]byte, error) {
			if args[0] == "rev-parse" {
				return []byte("abc123\n"), nil
			}
			return nil, nil
		},
		RunWithEnv: nil,
	}
	tip, err := g.Restore(
		context.Background(), "o", "n", "agent/x", filepath.Join(t.TempDir(), "d"),
	)
	require.NoError(t, err)
	assert.Equal(t, "abc123", tip)
}

func TestAFailedJobCloneRebuildsTheMirrorAndRetriesOnce(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	mirror := filepath.Join(dir, "mirrors", "o", "n.git")
	dest := filepath.Join(t.TempDir(), "d")

	// remote update ok, job clone fails, then mirror clone and job clone.
	require.NoError(t, os.MkdirAll(mirror, 0o755))
	var calls []string
	g := failingGit(dir, 2, &calls)
	require.NoError(t, g.Clone(context.Background(), "o", "n", "main", "agent/x", dest))
	assert.Equal(t,
		[]string{"remote", "clone", "clone", "clone", "remote", "checkout"}, calls)

	// A second failure is returned.
	require.NoError(t, os.MkdirAll(mirror, 0o755))
	calls = nil
	g = failingGit(dir, 2, &calls)
	first := g.Run
	g.Run = func(c context.Context, d string, a ...string) ([]byte, error) {
		out, err := first(c, d, a...)
		if err == nil && len(calls) == 4 {
			return []byte("again"), errors.New("exit 128")
		}
		return out, err
	}
	err := g.Clone(context.Background(), "o", "n", "main", "agent/x", dest)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "again")

	// Restore retries too.
	require.NoError(t, os.MkdirAll(mirror, 0o755))
	calls = nil
	g = failingGit(dir, 2, &calls)
	_, err = g.Restore(context.Background(), "o", "n", "agent/x", dest)
	require.NoError(t, err)
	assert.Equal(t,
		[]string{"remote", "clone", "clone", "clone", "remote", "rev-parse"}, calls)
}

func TestARebuildThatFailsIsReturnedAndAnUnopenableLockFails(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	mirror := filepath.Join(dir, "mirrors", "o", "n.git")
	require.NoError(t, os.MkdirAll(mirror, 0o755))
	n := 0
	g := &jobloop.Git{
		Dir:       dir,
		RemoteURL: func(string, string) string { return "x" },
		Run: func(context.Context, string, ...string) ([]byte, error) {
			n++
			if n >= 2 { // the job clone, then the mirror's re-clone
				return []byte("nope"), errors.New("exit 128")
			}
			return nil, nil
		},
		RunWithEnv: nil,
	}
	err := g.Clone(context.Background(), "o", "n", "main", "agent/x",
		filepath.Join(t.TempDir(), "d"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nope")

	// The lock path is a directory, so it can't be opened.
	require.NoError(t, os.RemoveAll(mirror+".lock"))
	require.NoError(t, os.MkdirAll(mirror+".lock", 0o755))
	err = g.Clone(context.Background(), "o", "n", "main", "agent/x",
		filepath.Join(t.TempDir(), "d"))
	require.ErrorContains(t, err, "mirror lock")
	_, err = g.Restore(context.Background(), "o", "n", "agent/x",
		filepath.Join(t.TempDir(), "d"))
	require.ErrorContains(t, err, "mirror lock")
}

func TestCloneRepairsAMirrorWhoseRefPointsAtAMissingObject(t *testing.T) {
	t.Parallel()
	origin := filepath.Join(t.TempDir(), "origin")
	require.NoError(t, os.MkdirAll(origin, 0o755))
	gitIn(t, origin, "init", "-b", "main")
	gitIn(t, origin, "commit", "--allow-empty", "-m", "one")
	tip := gitIn(t, origin, "rev-parse", "HEAD")

	dir := t.TempDir()
	mirror := filepath.Join(dir, "mirrors", "o", "n.git")
	require.NoError(t, os.MkdirAll(filepath.Dir(mirror), 0o755))
	gitIn(t, dir, "clone", "--mirror", "--", origin, mirror)
	ref := filepath.Join(mirror, "refs", "heads", "main")
	require.NoError(t, os.MkdirAll(filepath.Dir(ref), 0o755))
	require.NoError(t,
		os.WriteFile(ref, []byte(strings.Repeat("a", len(tip))+"\n"), 0o600))

	g := &jobloop.Git{
		Dir:        dir,
		RemoteURL:  func(string, string) string { return origin },
		Run:        nil,
		RunWithEnv: nil,
	}
	dest := filepath.Join(t.TempDir(), "d")
	require.NoError(t, g.Clone(context.Background(), "o", "n", "main", "agent/x", dest))
	assert.Equal(t, tip, gitIn(t, dest, "rev-parse", "HEAD"))
}

func TestFetchBaseBringsTheMirrorsBaseIntoTheCloneAsOrigin(t *testing.T) {
	t.Parallel()
	origin := filepath.Join(t.TempDir(), "origin")
	require.NoError(t, os.MkdirAll(origin, 0o755))
	gitIn(t, origin, "init", "-b", "main")
	gitIn(t, origin, "commit", "--allow-empty", "-m", "one")
	g := &jobloop.Git{
		Dir:        t.TempDir(),
		RemoteURL:  func(string, string) string { return origin },
		Run:        nil,
		RunWithEnv: nil,
	}
	dest := filepath.Join(t.TempDir(), "d")
	require.NoError(t, g.Clone(context.Background(), "o", "n", "main", "agent/x", dest))

	gitIn(t, origin, "commit", "--allow-empty", "-m", "two")
	tip := gitIn(t, origin, "rev-parse", "HEAD")
	require.NoError(t, g.FetchBase(context.Background(), "o", "n", "main", dest))
	assert.Equal(t, tip, gitIn(t, dest, "rev-parse", "origin/main"))
}

func TestFetchBaseFailsOnANonRepoAndOnAFailedGit(t *testing.T) {
	t.Parallel()
	g := &jobloop.Git{
		Dir:       t.TempDir(),
		RemoteURL: func(string, string) string { return "https://example.com/o/n.git" },
		Run: func(context.Context, string, ...string) ([]byte, error) {
			return nil, errors.New("down")
		},
		RunWithEnv: nil,
	}
	require.Error(t, g.FetchBase(context.Background(), "o", "n", "main", t.TempDir()))

	clone := t.TempDir()
	gitIn(t, clone, "init", "-b", "main")
	require.ErrorContains(t,
		g.FetchBase(context.Background(), "o", "n", "main", clone), "git")
}

func TestCommitTrackedCommitsEditsAndKeepsUntrackedFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	run := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@x",
			"GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@x")
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		return strings.TrimSpace(string(out))
	}
	run("init", "-q")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Makefile"), []byte("a\n"), 0o600))
	run("add", ".")
	run("commit", "-q", "-m", "init")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Makefile"), []byte("b\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "new.txt"), []byte("n\n"), 0o600))

	g := &jobloop.Git{Dir: t.TempDir(), RemoteURL: nil, Run: nil, RunWithEnv: nil}
	require.NoError(t, g.CommitTracked(context.Background(), dir))

	assert.Empty(t, run("diff", "HEAD", "--", "Makefile"))
	assert.Equal(t, "2", run("rev-list", "--count", "HEAD"))
	assert.Contains(t, run("status", "--porcelain"), "?? new.txt")

	require.NoError(t, g.CommitTracked(context.Background(), dir))
	assert.Equal(t, "2", run("rev-list", "--count", "HEAD"))
}

func TestGitWithEnvironmentUsesTheHooksInOrderOfPreference(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var sawEnv []string
	withEnv := &jobloop.Git{
		Dir: "", RemoteURL: nil, Run: nil,
		RunWithEnv: func(
			_ context.Context, _ string, env []string, _ ...string,
		) ([]byte, error) {
			sawEnv = env
			return []byte("env"), nil
		},
	}
	out, err := withEnv.ExecEnv(ctx, "", []string{"A=1"}, "x")
	require.NoError(t, err)
	assert.Equal(t, "env", string(out))
	assert.Equal(t, []string{"A=1"}, sawEnv)

	plain := &jobloop.Git{
		Dir: "", RemoteURL: nil, RunWithEnv: nil,
		Run: func(_ context.Context, _ string, args ...string) ([]byte, error) {
			return []byte(strings.Join(args, " ")), nil
		},
	}
	out, err = plain.ExecEnv(ctx, "", []string{"A=1"}, "a", "b")
	require.NoError(t, err)
	assert.Equal(t, "a b", string(out))

	actual := &jobloop.Git{Dir: "", RemoteURL: nil, Run: nil, RunWithEnv: nil}
	ident := []string{"GIT_AUTHOR_NAME=zed", "GIT_AUTHOR_EMAIL=z@example.com"}
	out, err = actual.ExecEnv(ctx, t.TempDir(), ident,
		"var", "GIT_AUTHOR_IDENT")
	require.NoError(t, err)
	assert.Contains(t, string(out), "zed", "the environment reaches git")
}
