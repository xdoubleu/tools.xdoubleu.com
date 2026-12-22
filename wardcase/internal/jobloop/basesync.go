package jobloop

import (
	"bytes"
	"context"
	"io"
	"strings"
)

const (
	// syncExitMerged is what syncScript returns when it merged the base.
	syncExitMerged = 0
	// syncExitConflict is what syncScript returns when the merge conflicted
	// outside the generated stubs; it has aborted the merge and the agent must
	// resolve it.
	syncExitConflict = 3
	// syncExitGenerated is what syncScript returns when the only conflicts are
	// committed generated stubs. It leaves the merge in progress to regenerate.
	syncExitGenerated = 5
)

// syncScript merges origin/$1 into the branch when the branch lacks its tip,
// first fetching it (best effort) because a sandbox with its own clone does not
// see the host's fetch. It runs in the job VM, so the host never runs a merge in
// the agent's clone. A
// conflict in the committed generated stubs is left in progress (their content
// is derived from the protos); any other conflict is aborted, so the agent gets a
// clean tree. A dirty or up-to-date branch is left alone.
const syncScript = `git fetch --quiet origin "$1" >/dev/null 2>&1
git merge-base --is-ancestor "origin/$1" HEAD 2>/dev/null && exit 4
git rev-parse --verify -q "origin/$1" >/dev/null || exit 4
git diff --quiet && git diff --cached --quiet || exit 4
git -c user.name=factory-runner -c user.email=factory-runner@localhost \
  merge --no-edit "origin/$1" >/dev/null 2>&1 && exit 0
files=$(git diff --name-only --diff-filter=U)
for f in $files; do
  case "$f" in
    api/gen/*|web/lib/gen/*) ;;
    *) git merge --abort; exit 3 ;;
  esac
done
[ -n "$files" ] && exit 5
git merge --abort
exit 3`

// regenStubsScript finishes a merge whose only conflicts are committed generated
// stubs: take the base's copy and regenerate both trees, since their content is
// derived from the protos, then commit the merge.
const regenStubsScript = `f=$(git diff --name-only --diff-filter=U) &&
git checkout --theirs -- $f &&
( cd api && make proto/generate/local ) &&
( cd web && npm run generate:local ) &&
git add -A &&
git -c user.name=factory-runner -c user.email=factory-runner@localhost \
  commit --no-edit -q`

// generatedAdvice tells the agent how to resolve conflicts in generated stubs:
// buf.build is unreachable from the sandbox, so only the /local generators work.
const generatedAdvice = "For conflicts in generated stubs (api/gen, web/lib/gen) " +
	"take the base's version, then run `make proto/generate/local` in api/ and " +
	"`npm run generate:local` in web/ instead of hand-resolving; the plain " +
	"generators need buf.build, which the sandbox cannot reach."

// mergeByHand tells the agent how to merge the base itself.
func mergeByHand(base string) string {
	return "Merge origin/" + base + " into the current branch (a merge, not a " +
		"rebase: the runner pushes a fast-forward), resolve the conflicts, run " +
		"the gates, commit, and write the outcome again. " + generatedAdvice
}

// syncBase brings the base branch's tip into a branch that is behind it, so the
// gates run on a go.mod and toolchain pin that match the image. A conflict that
// touches only committed generated stubs is resolved by regenerating them;
// merged reports whether it made a merge commit, and advice is the agent's
// instructions when it could not.
func (l *jobLoop) syncBase() (bool, string) {
	base := l.job.DefaultBranch
	err := l.r.Git.FetchBase(l.ctx, l.job.RepoOwner, l.job.RepoName, base,
		l.dirs.clone)
	if err != nil {
		l.r.Log.Warn("could not fetch the base branch", "job", l.job.ID,
			"error", scrub(err.Error(), l.token))
		return false, ""
	}
	var out bytes.Buffer
	code, err := l.session.Exec(l.ctx,
		[]string{bashCmd, "-c", syncScript, "sync", base}, "", &out)
	if err != nil {
		return false, ""
	}
	switch code {
	case syncExitMerged:
		return true, ""
	case syncExitGenerated:
		if l.regenStubs() {
			return true, ""
		}
		l.abortMerge()
		return false, l.conflictAdvice(base)
	case syncExitConflict:
		return false, l.conflictAdvice(base)
	default:
		return false, ""
	}
}

// conflictAdvice is the agent's instructions for a conflict it must resolve.
func (l *jobLoop) conflictAdvice(base string) string {
	return "The branch is behind " + base + " and merging origin/" + base +
		" conflicts. Fetch origin/" + base + " first. " +
		mergeByHand(base)
}

// regenStubs regenerates the committed stubs of a merge whose conflicts are all
// in them; false, leaving the merge for abortMerge, when regeneration fails.
func (l *jobLoop) regenStubs() bool {
	ctx, cancel := context.WithTimeout(l.ctx, gateLimit)
	defer cancel()
	var out bytes.Buffer
	code, err := l.session.Exec(ctx,
		[]string{bashCmd, "-c", regenStubsScript}, "", &out)
	if err != nil || code != 0 {
		l.r.Log.Warn("could not regenerate the generated stubs", "job", l.job.ID,
			"error", scrub(strings.TrimSpace(out.String()), l.token))
		return false
	}
	return true
}

// abortMerge clears a conflicted merge the runner could not resolve, so the agent
// gets a clean tree.
func (l *jobLoop) abortMerge() {
	code, err := l.session.Exec(l.ctx,
		[]string{bashCmd, "-c", "git merge --abort"}, "", io.Discard)
	if err != nil || code != 0 {
		l.r.Log.Warn("could not abort the merge", "job", l.job.ID)
	}
}
