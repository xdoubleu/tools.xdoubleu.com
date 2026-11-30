package ward

import (
	"context"
	"regexp"
	"strings"
)

// remoteRepo matches the owner/name of a GitHub remote, https or ssh.
var remoteRepo = regexp.MustCompile(`github\.com[:/]([^/\s]+/[^/\s]+?)(?:\.git)?/?$`)

// RepoOfOrigin is the owner/name of the checkout's origin, "" when it has none or
// is not on GitHub.
func RepoOfOrigin(ctx context.Context, git GitFunc, checkout string) string {
	if git == nil {
		return ""
	}
	out, err := git(ctx, checkout, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	if m := remoteRepo.FindStringSubmatch(strings.TrimSpace(out)); m != nil {
		return m[1]
	}
	return ""
}

// addRepoEnv names the board repo for the harness as FACTORY_REPO, which the board's
// tools take wherever they take a repo id. A job's FACTORY_REPO_ID is the runner's.
func (r *Runner) addRepoEnv(
	ctx context.Context, env map[string]string, checkout string,
) {
	if repo := RepoOfOrigin(ctx, r.Git, checkout); repo != "" {
		env["FACTORY_REPO"] = repo
	}
}
