package jobloop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ErrHostCheck marks a finished job whose work the host won't publish; its
// message says why and becomes the job's outcome.
var ErrHostCheck = errors.New("host check failed")

// NoCommitsWhy is the host check's reason for a branch without commits.
const NoCommitsWhy = "the agent made no commits on the branch"

// NoChangeWhy is the host check's reason for commits that add up to no change.
const NoChangeWhy = "the agent's commits change nothing"

const (
	// MinSecretLen skips values too short to search for without false hits.
	MinSecretLen = 8
	shortHashLen = 12
)

// Reviewed is the host's copy of a job's branch after it passed the checks. It
// lives in a repo of the host's own, so pushing it never involves the agent's
// clone; Close removes it.
type Reviewed struct {
	g      *Git
	dir    string
	branch string
}

// Head is the commit the reviewed branch is at, or "" when git can't say.
func (r *Reviewed) Head(ctx context.Context) string {
	out, err := r.g.Exec(ctx, r.dir, "rev-parse", "refs/heads/"+r.branch)
	if err != nil {
		return ""
	}
	return string(bytes.TrimSpace(out))
}

// Exec runs git in the host's copy.
func (r *Reviewed) Exec(ctx context.Context, args ...string) ([]byte, error) {
	return r.g.Exec(ctx, r.dir, args...)
}

// ExecEnv is Exec with extra environment.
func (r *Reviewed) ExecEnv(
	ctx context.Context,
	env []string,
	args ...string,
) ([]byte, error) {
	return r.g.ExecEnv(ctx, r.dir, env, args...)
}

// Branch is the reviewed branch's name.
func (r *Reviewed) Branch() string { return r.branch }

// Close removes the host's copy.
func (r *Reviewed) Close() { _ = os.RemoveAll(r.dir) }

// Inspect checks the work an agent left on branch before anything is pushed: it
// has commits that change something and no secret value is in any commit,
// message or author. The clone belongs to the agent, so nothing runs in it: the
// branch is fetched, objects verified, into a
// throwaway repo of the host's (so a rejected commit never reaches the mirror
// later jobs clone from) and every check reads that copy. A branch that passes
// comes back as that copy, for pushing; the caller closes it.
func (g *Git) Inspect(
	ctx context.Context,
	owner, name, base, branch, jobID, cloneDir, since string,
	secrets []string,
) (*Reviewed, error) {
	if err := plainGitDir(cloneDir); err != nil {
		return nil, err
	}
	mirror := filepath.Join(g.Dir, "mirrors", owner, name+".git")
	review := filepath.Join(g.Dir, "reviews", jobID+".git")
	if err := os.RemoveAll(review); err != nil {
		return nil, fmt.Errorf("clear the review repo: %w", err)
	}
	reviewed := &Reviewed{g: g, dir: review, branch: branch}
	err := g.review(ctx, mirror, review, base, branch, cloneDir, since, secrets)
	if err != nil {
		reviewed.Close()
		return nil, err
	}
	return reviewed, nil
}

func (g *Git) review(
	ctx context.Context,
	mirror, review, base, branch, cloneDir, since string,
	secrets []string,
) error {
	if err := os.MkdirAll(filepath.Dir(review), GitDirPerm); err != nil {
		return fmt.Errorf("create the review dir: %w", err)
	}
	err := g.MustExec(ctx, "", "clone", "--bare", "--no-hardlinks", "--", mirror, review)
	if err != nil {
		return err
	}
	err = g.MustExec(ctx, review,
		"-c", "core.hooksPath=/dev/null", "-c", "transfer.fsckObjects=true",
		"fetch", "--no-tags", "--no-write-fetch-head", "--",
		cloneDir, "+refs/heads/"+branch+":refs/heads/"+branch)
	if err != nil {
		return fmt.Errorf("%w: could not read the branch %s from the clone: %w",
			ErrHostCheck, branch, err)
	}

	from, to := "refs/heads/"+base, "refs/heads/"+branch
	if since != "" {
		// A Reply's job answers for the commits it added, not the earlier ones.
		from = since
		err = g.MustExec(ctx, review, "merge-base", "--is-ancestor", since, to)
		if err != nil {
			return fmt.Errorf("%w: the branch no longer builds on where the job "+
				"began (commit %s): merge instead of rebasing, so that commit stays in "+
				"the history", ErrHostCheck, since)
		}
	}
	span := from + ".." + to
	if since != "" && g.commitCount(ctx, review, span) == 0 {
		// A resume that only re-ran checks adds nothing: the branch's earlier
		// work is what gets published, so it is the work that's checked.
		from = "refs/heads/" + base
		span = from + ".." + to
	}
	if err = g.hasChanges(ctx, review, span, from+"..."+to); err != nil {
		return err
	}
	return g.noSecrets(ctx, review, span, secrets)
}

// plainGitDir refuses a clone whose .git (or the parts git reads objects and
// refs from) the agent turned into a pointer to another place on the host, or
// gave borrowed objects.
func plainGitDir(cloneDir string) error {
	dotGit := filepath.Join(cloneDir, ".git")
	for _, dir := range []string{
		dotGit,
		filepath.Join(dotGit, "objects"),
		filepath.Join(dotGit, "objects", "info"),
		filepath.Join(dotGit, "refs"),
	} {
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			return fmt.Errorf("%w: the clone's .git is not a plain directory", ErrHostCheck)
		}
	}
	alternates := filepath.Join(dotGit, "objects", "info", "alternates")
	if _, err := os.Lstat(alternates); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: the clone borrows objects from elsewhere", ErrHostCheck)
	}
	return nil
}

// commitCount is how many commits span holds, or -1 when git can't say.
func (g *Git) commitCount(ctx context.Context, review, span string) int {
	out, err := g.Exec(ctx, review, "rev-list", "--count", span)
	if err != nil {
		return -1
	}
	n, convErr := strconv.Atoi(strings.TrimSpace(string(out)))
	if convErr != nil {
		return -1
	}
	return n
}

// hasChanges refuses a branch with no commits, or whose commits add up to no
// change from base (an empty commit, or a change and its revert).
func (g *Git) hasChanges(ctx context.Context, review, span, net string) error {
	out, err := g.Exec(ctx, review, "rev-list", "--count", span)
	if err != nil {
		return fmt.Errorf("%w: could not count commits: %w", ErrHostCheck, err)
	}
	n, convErr := strconv.Atoi(strings.TrimSpace(string(out)))
	if convErr != nil || n == 0 {
		return fmt.Errorf("%w: %s", ErrHostCheck, NoCommitsWhy)
	}
	out, err = g.Exec(ctx, review, "diff", "--name-only", "--no-ext-diff", net)
	if err != nil {
		return fmt.Errorf("%w: could not list changed files: %w", ErrHostCheck, err)
	}
	if strings.TrimSpace(string(out)) == "" {
		return fmt.Errorf("%w: %s", ErrHostCheck, NoChangeWhy)
	}
	return nil
}

// noSecrets looks for each secret in every commit's changes (merges included),
// message and author, so a value committed and removed again is still found. The
// value is never printed.
func (g *Git) noSecrets(
	ctx context.Context,
	review, span string,
	secrets []string,
) error {
	meta, err := g.Exec(ctx, review, "log", "--format=%H %an %ae %cn %ce%n%B", span)
	if err != nil {
		return fmt.Errorf("%w: could not read the commits: %w", ErrHostCheck, err)
	}
	for _, secret := range secrets {
		if len(secret) < MinSecretLen {
			continue
		}
		if bytes.Contains(meta, []byte(secret)) {
			return fmt.Errorf("%w: a credential value appears in a commit message or author",
				ErrHostCheck)
		}
		out, logErr := g.Exec(ctx, review, "log", "-m", "--no-ext-diff", "--no-textconv",
			"--format=%H", "-S"+secret, span)
		if logErr != nil {
			return fmt.Errorf("%w: could not search the commits: %w", ErrHostCheck, logErr)
		}
		if hash := firstLine(strings.TrimSpace(string(out))); hash != "" {
			return fmt.Errorf("%w: a credential value appears in commit %s",
				ErrHostCheck, hash[:min(len(hash), shortHashLen)])
		}
	}
	return nil
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
