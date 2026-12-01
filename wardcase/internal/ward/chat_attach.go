package ward

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// AttachRepo clones src into the directory of a chat that has no repo, on a new
// branch cut from src.Base, or from the remote's default branch when that is
// empty. The VM already shows the directory as /work, so the chat goes on in the
// same session. It must not run beside a prompt or a switch.
func (c *Chat) AttachRepo(ctx context.Context, src Source) error {
	if !c.sess.plain || c.sess.branch != "" {
		return errors.New("the chat already has a repo")
	}
	if src.URL == "" || src.Branch == "" {
		return errors.New("a repo needs a URL and a branch")
	}
	rr := *c.r
	git := c.r.Git
	rr.Git = func(ctx context.Context, dir string, args ...string) (string, error) {
		return git(ctx, dir, append(safeGit(), args...)...)
	}
	dir := c.sess.path
	if _, err := rr.Git(ctx, dir, "init", "--quiet"); err != nil {
		return fmt.Errorf("init the clone: %w", err)
	}
	ref := headRef
	if src.Base != "" {
		ref = "refs/heads/" + src.Base
	}
	if err := rr.network(ctx, src, dir, "fetch", "--no-tags", "--no-recurse-submodules",
		"--", src.URL, ref); err != nil {
		return fmt.Errorf("fetch %s: %w", src.URL, err)
	}
	base, err := rr.Git(ctx, dir, "rev-parse", "FETCH_HEAD")
	if err != nil {
		return fmt.Errorf("find the base commit: %w", err)
	}
	base = strings.TrimSpace(base)
	// The remote's branches, so only the chat's own commits count as unpushed.
	if err = rr.network(ctx, src, dir, "fetch", "--prune", "--no-tags",
		"--no-recurse-submodules", "--", src.URL,
		"+refs/heads/*:refs/remotes/origin/*"); err != nil {
		return fmt.Errorf("fetch the branches of %s: %w", src.URL, err)
	}
	if _, err = rr.Git(ctx, dir, "remote", "add", "origin", src.URL); err != nil {
		return fmt.Errorf("add the remote: %w", err)
	}
	_, err = rr.Git(ctx, dir, "checkout", "--quiet", "-b", src.Branch, base)
	if err != nil {
		return fmt.Errorf("check out %s: %w", src.Branch, err)
	}
	_, _ = rr.Git(ctx, dir, "config", "branch."+src.Branch+"."+baseConfig, base)
	c.sess = session{
		path: dir, branch: src.Branch, home: filepath.Join(dir, ".git"), plain: true,
	}
	return nil
}
