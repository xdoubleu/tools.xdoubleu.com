package jobloop_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

const (
	doneTask  = "aaaaaaaa-0000-0000-0000-000000000001"
	openTask  = "aaaaaaaa-0000-0000-0000-000000000002"
	otherTask = "aaaaaaaa-0000-0000-0000-000000000003"
)

func lister(finished []string, err error) *fakeLister {
	return &fakeLister{finished: finished, err: err, asked: nil}
}

type fakeLister struct {
	finished []string
	err      error
	asked    [][]string
}

func (f *fakeLister) ListFinishedTasks(
	_ context.Context, _ string, ids []string,
) ([]string, error) {
	f.asked = append(f.asked, ids)
	return f.finished, f.err
}

func clean(dir string, api *fakeLister) {
	jobloop.CleanSessions(
		context.Background(), api, "token", dir,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
}

// sessionDirs makes a session directory for each name under dir.
func sessionDirs(t *testing.T, dir string, names ...string) string {
	t.Helper()
	root := filepath.Join(dir, "sessions")
	for _, name := range names {
		require.NoError(t, os.MkdirAll(filepath.Join(root, name, "projects"), 0o755))
	}
	return root
}

func TestSessionsOfDoneTasksAreDeletedAndTheRestKept(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	api := lister([]string{doneTask}, nil)
	root := sessionDirs(t, dir, doneTask, openTask, "not-a-task")
	require.NoError(t, os.WriteFile(filepath.Join(root, otherTask), nil, 0o600))

	clean(dir, api)

	assert.NoDirExists(t, filepath.Join(root, doneTask))
	assert.DirExists(t, filepath.Join(root, openTask))
	assert.DirExists(t, filepath.Join(root, "not-a-task"))
	assert.FileExists(t, filepath.Join(root, otherTask), "a file is not a session")
	require.Len(t, api.asked, 1)
	assert.ElementsMatch(t, []string{doneTask, openTask}, api.asked[0])
}

func TestTheServerCannotNameADirectoryItWasNotAsked(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := sessionDirs(t, dir, openTask, "keep")
	api := lister([]string{"keep", "../keep", otherTask, openTask + "/projects"}, nil)

	clean(dir, api)

	assert.DirExists(t, filepath.Join(root, openTask, "projects"))
	assert.DirExists(t, filepath.Join(root, "keep"))
}

func TestNoSessionsMeansNoQuestion(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	api := lister(nil, nil)
	clean(dir, api)
	assert.Empty(t, api.asked, "no sessions directory")

	sessionDirs(t, dir, "not-a-task")
	clean(dir, api)
	assert.Empty(t, api.asked, "nothing that looks like a task")
}

func TestAFailedQuestionDeletesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := sessionDirs(t, dir, doneTask)

	clean(dir, lister([]string{doneTask}, errors.New("server down")))

	assert.DirExists(t, filepath.Join(root, doneTask))
}

func TestManySessionsAreAskedAboutInBatchesOf500(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	names := make([]string, 501)
	for i := range names {
		names[i] = fmt.Sprintf("bbbbbbbb-0000-0000-0000-%012d", i)
	}
	sessionDirs(t, dir, names...)
	api := lister(nil, nil)

	clean(dir, api)

	require.Len(t, api.asked, 2)
	assert.Len(t, api.asked[0], 500)
	assert.Len(t, api.asked[1], 1)
}

func TestASessionWithReadOnlyFilesIsDeleted(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := sessionDirs(t, dir, doneTask)
	mod := filepath.Join(root, doneTask, "gomodcache", "example.com", "m@v1")
	require.NoError(t, os.MkdirAll(mod, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(mod, "m.go"), nil, 0o444))
	require.NoError(t, os.Chmod(mod, 0o555))

	clean(dir, lister([]string{doneTask}, nil))

	assert.NoDirExists(t, filepath.Join(root, doneTask))
}
