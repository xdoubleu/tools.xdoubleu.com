package ward

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// Discard removes a chat's worktree and its branch, whatever the worktree holds.
// A worktree that is already gone is not an error.
func (r *Runner) Discard(ctx context.Context, path string) error {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if r.isScratch(path) {
		return os.RemoveAll(path) //nolint:wrapcheck // names the path
	}
	rr := *r
	rr.Git = func(ctx context.Context, dir string, args ...string) (string, error) {
		return r.Git(ctx, dir, append(safeGit(), args...)...)
	}
	sess, ok := rr.reuse(ctx, path)
	if !ok {
		return fmt.Errorf("%s is not a git worktree", path)
	}
	_, err := rr.Git(ctx, sess.home, "worktree", "remove", "--force", sess.path)
	if err != nil {
		return fmt.Errorf("remove the worktree: %w", err)
	}
	if b := strings.TrimSpace(sess.branch); b != "" && b != headRef {
		_, _ = rr.Git(ctx, sess.home, "branch", "-D", b)
	}
	return nil
}
