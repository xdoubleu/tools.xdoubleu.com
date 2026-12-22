package jobloop

import (
	"context"
	"os"
	"path/filepath"
)

// chatRepoGlob matches the cached clones of the repos chats work in, where a
// handed-off chat's branch lives.
func (r *JobRunner) chatRepoGlob() string {
	return filepath.Join(r.DataDir, "chats", "repos", "*", "repo")
}

// chatRepoWith is the cached clone of a chat's repo that holds branch, or "".
func (r *JobRunner) chatRepoWith(ctx context.Context, branch string) string {
	matches, _ := filepath.Glob(r.chatRepoGlob()) // only a bad pattern errs
	for _, repo := range matches {
		if _, err := r.Git.Exec(ctx, repo,
			"rev-parse", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
			return repo
		}
	}
	return ""
}

// cloneLocal makes the job's clone from a handed-off chat's branch, committed on
// this Mac and never pushed; it reports false when no chat clone holds the branch.
func (r *JobRunner) cloneLocal(
	ctx context.Context,
	job *ClaimedJob,
	cloneDir string,
) (bool, error) {
	src := r.chatRepoWith(ctx, job.Branch)
	if src == "" {
		return false, nil
	}
	if err := r.Git.MustExec(ctx, "", "clone", "--no-hardlinks", "--branch",
		job.Branch, "--", src, cloneDir); err != nil {
		_ = os.RemoveAll(cloneDir)
		return false, err
	}
	// The clone points at the real remote, not the chat's cache.
	err := r.Git.MustExec(ctx, cloneDir, "remote", "set-url", "origin",
		r.Git.RemoteURL(job.RepoOwner, job.RepoName))
	return err == nil, err
}
