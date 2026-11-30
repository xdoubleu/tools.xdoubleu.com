package ward

import (
	"context"
	"fmt"
	"strings"
)

// Commit commits everything a closed chat left uncommitted in its worktree to the
// worktree's branch, and returns the branch's head. A worktree with nothing
// uncommitted returns its head unchanged; nothing is pushed.
func (r *Runner) Commit(ctx context.Context, path, message string) (string, error) {
	rr := *r
	rr.Git = func(ctx context.Context, dir string, args ...string) (string, error) {
		return r.Git(ctx, dir, append(safeGit(), args...)...)
	}
	sess, ok := rr.reuse(ctx, path)
	if !ok || sess.plain {
		return "", fmt.Errorf("%s is not a git worktree", path)
	}
	status, err := rr.Git(ctx, path, "status", "--porcelain")
	if err != nil {
		return "", fmt.Errorf("read the worktree's state: %w", err)
	}
	if strings.TrimSpace(status) != "" {
		if _, err = rr.Git(ctx, path, "add", "-A"); err != nil {
			return "", fmt.Errorf("stage the changes: %w", err)
		}
		if _, err = rr.Git(ctx, path,
			"-c", "user.name=wardcase", "-c", "user.email=wardcase@localhost",
			"commit", "--no-verify", "-m", message); err != nil {
			return "", fmt.Errorf("commit the changes: %w", err)
		}
	}
	head, err := rr.Git(ctx, path, "rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("read the head: %w", err)
	}
	return strings.TrimSpace(head), nil
}
