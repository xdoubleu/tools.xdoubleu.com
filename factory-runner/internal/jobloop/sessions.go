package jobloop

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

// MaxSessionQuery is the most task ids one ListFinishedTasks call may carry.
const MaxSessionQuery = 500

// FinishedLister is the server side of CleanSessions.
type FinishedLister interface {
	// ListFinishedTasks returns those of the given task ids that are Done or gone,
	// whose session state can be deleted.
	ListFinishedTasks(
		ctx context.Context,
		token string,
		taskIDs []string,
	) ([]string, error)
}

// TaskIDPattern is a task id: T-<number>, or the UUID of a task from before
// numbers. It names a session directory.
var TaskIDPattern = regexp.MustCompile(
	`^(T-[0-9]{1,18}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$`,
)

// CleanSessions deletes the session state of tasks the server reports as Done or
// gone. The server is untrusted, so it can only name directories the runner asked
// about: each is a UUID-named directory it found itself. A failure is only logged;
// the next job tries again.
func CleanSessions(
	ctx context.Context,
	api FinishedLister,
	token, dataDir string,
	log *slog.Logger,
) {
	root := filepath.Join(dataDir, "sessions")
	ids := sessionTasks(root, log)
	for len(ids) > 0 {
		batch := ids[:min(len(ids), MaxSessionQuery)]
		ids = ids[len(batch):]
		finished, err := api.ListFinishedTasks(ctx, token, batch)
		if err != nil {
			if ctx.Err() == nil {
				log.Warn("could not ask which tasks are finished", "error", err)
			}
			return
		}
		deleteSessions(root, batch, finished, log)
	}
}

// sessionTasks are the task ids that have a session directory under root.
func sessionTasks(root string, log *slog.Logger) []string {
	entries, err := os.ReadDir(root)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Warn("could not list the session directories", "error", err)
		}
		return nil
	}
	var ids []string
	for _, entry := range entries {
		if entry.IsDir() && TaskIDPattern.MatchString(entry.Name()) {
			ids = append(ids, entry.Name())
		}
	}
	return ids
}

// deleteSessions removes the finished tasks' directories, but only those the
// runner asked about.
func deleteSessions(root string, asked, finished []string, log *slog.Logger) {
	for _, id := range finished {
		if !slices.Contains(asked, id) {
			continue
		}
		if err := RemoveAll(filepath.Join(root, id)); err != nil {
			log.Warn("could not delete a session directory", "task", id, "error", err)
		}
	}
}

// RemoveAll is os.RemoveAll for a tree that may hold read-only directories,
// such as a Go module cache.
func RemoveAll(path string) error {
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(p, 0o700) //nolint:gosec // owner-only, so the tree can be emptied
		}
		return nil
	})
	return os.RemoveAll(path)
}

// CleanSessions deletes the session state of tasks the server reports as Done
// or gone.
func (r *JobRunner) CleanSessions(ctx context.Context) {
	CleanSessions(ctx, r.API, r.Token, r.DataDir, r.Log)
}
