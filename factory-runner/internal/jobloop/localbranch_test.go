package jobloop_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// chatRepo makes the cached clone of a chat's repo, with the chat's branch
// committed and not pushed.
func chatRepo(t *testing.T, env *jobEnv) {
	t.Helper()
	repo := filepath.Join(env.dir, "chats", "repos", "0123abcd", "repo")
	require.NoError(t, os.MkdirAll(repo, 0o755))
	gitIn(t, repo, "init", "-q", "-b", branch)
	gitIn(t, repo, "-c", "user.name=a", "-c", "user.email=a@example.com",
		"commit", "-q", "--allow-empty", "-m", "start")
	commitFile(repo, "chat.txt", "from the chat")
}

func TestAHandedOffJobContinuesTheChatsBranchFromThisMac(t *testing.T) {
	job := newJob()
	job.LocalBranch = true
	env := newEnv(t, writes("Done.", 0), job)
	chatRepo(t, env)

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	clone := env.sandbox.specs[0].CloneDir
	assert.FileExists(t, filepath.Join(clone, "chat.txt"))
	assert.FileExists(t, filepath.Join(clone, "agent.txt"))
	assert.Equal(t, env.remote, gitIn(t, clone, "remote", "get-url", "origin"))
}

func TestAHandedOffJobWithoutTheChatsCloneStartsFromTheBase(t *testing.T) {
	job := newJob()
	job.LocalBranch = true
	env := newEnv(t, writes("Done.", 0), job)

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	assert.NoFileExists(t, filepath.Join(env.sandbox.specs[0].CloneDir, "chat.txt"))
}

func TestAnOrdinaryJobIgnoresAChatsBranchOfTheSameName(t *testing.T) {
	env := newEnv(t, writes("Done.", 0), newJob())
	chatRepo(t, env)

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	assert.NoFileExists(t, filepath.Join(env.sandbox.specs[0].CloneDir, "chat.txt"))
}
