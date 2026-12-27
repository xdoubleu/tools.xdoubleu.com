package jobloop_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

func pendingPR() jobloop.PullStatus {
	return jobloop.PullStatus{
		State: jobloop.PullOpen, HeadSHA: "", CI: jobloop.CIPending, Failed: nil,
		Conflict: false, NoChecks: false,
	}
}

func mergedPR() jobloop.PullStatus {
	return jobloop.PullStatus{
		State: jobloop.PullMerged, HeadSHA: "", CI: "", Failed: nil,
		Conflict: false, NoChecks: false,
	}
}

func TestAutoMergeLifecycleParksResumesOnRedCIAndEndsMerged(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(
		agentRuns("Did it"+passAll, true),
		agentRuns("Fixed CI"+passAll, true),
	))
	p.gh.statuses = []jobloop.PullStatus{pendingPR(), pendingPR(), mergedPR()}
	ctx := context.Background()

	_, err := p.runner.Next(ctx)
	require.NoError(t, err)
	require.Len(t, p.api.done(), 1, "the run ended with the pull request open")
	first := p.api.done()[0]
	assert.True(t, first.succeeded)
	assert.NotEmpty(t, first.prURL)
	assert.Len(t, p.sandbox.specs, 1, "one agent run; no VM kept")
	require.Len(t, p.gh.opened, 1)
	assert.False(t, p.gh.opened[0].NoAutoMerge)
	firstHead := p.remoteBranch(t)
	require.NotEmpty(t, firstHead)

	fix := replyJob()
	fix.Prompt = "CI failed on api-test: api-test broke"
	p.api.jobs = append(p.api.jobs, fix)
	_, err = p.runner.Next(ctx)
	require.NoError(t, err)
	require.Len(t, p.sandbox.specs, 2)
	resumed := p.sandbox.specs[1]
	assert.Equal(t, jobloop.ClaudeCode{Provider: ""}.Resume("sess-9"), resumed.Command)
	assert.Contains(t, resumed.Stdin, "api-test broke")
	require.Len(t, p.api.done(), 2)
	assert.True(t, p.api.done()[1].succeeded)
	assert.NotEqual(t, firstHead, p.remoteBranch(t), "the fix was pushed")

	merge := replyJob()
	merge.ID = "bbbbbbbb-bbbb-cccc-dddd-eeeeeeeeeeee"
	p.api.jobs = append(p.api.jobs, merge)
	_, err = p.runner.Next(ctx)
	require.NoError(t, err)
	require.Len(t, p.api.done(), 3)
	assert.True(t, p.api.done()[2].succeeded, "the merge ends the task as merged")
}

func TestOwnerReviewLifecycleParksWithoutAutoMerge(t *testing.T) {
	t.Parallel()
	p := newPublishing(t, attempts(agentRuns("Did it"+passAll, true)))
	p.api.jobs[0].Review = &jobloop.ReviewDecision{
		HumanReview: true, Reviewer: "xdoubleu",
	}
	p.gh.statuses = []jobloop.PullStatus{pendingPR()}

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, p.gh.opened, 1)
	assert.True(t, p.gh.opened[0].NoAutoMerge, "left for the owner to merge")
	require.Len(t, p.api.done(), 1)
	got := p.api.done()[0]
	assert.True(t, got.succeeded)
	assert.NotEmpty(t, got.prURL)
	assert.Len(t, p.sandbox.specs, 1, "the run parked after one agent run")
}

func TestConflictLifecycleMergesTheBaseResolvesPushesAndParks(t *testing.T) {
	t.Parallel()
	n := 0
	p := newPublishing(t, func(_ context.Context, spec jobloop.SandboxSpec) (int, error) {
		if len(spec.Command) > 1 && spec.Command[0] == "bash" {
			return 0, nil
		}
		n++
		code := agentRuns(fmt.Sprintf("Run %d", n)+passAll, false)(n, spec)
		clone := spec.CloneDir
		if n == 1 {
			require.NoError(t, os.WriteFile(
				filepath.Join(clone, "clash.txt"), []byte("mine"), 0o644))
			gitIn(t, clone, "add", "-A")
			gitIn(t, clone, "commit", "-m", "work on clash.txt")
			return code, nil
		}
		gitIn(t, clone, "-c", "user.name=a", "-c", "user.email=a@e.com",
			"merge", "-X", "theirs", "--no-edit", "origin/main")
		return code, nil
	})
	p.sandbox.realSync = true
	p.gh.statuses = []jobloop.PullStatus{pendingPR()}
	ctx := context.Background()

	_, err := p.runner.Next(ctx)
	require.NoError(t, err)
	advanceMain(t, p.remote, "clash.txt", "theirs")
	mainHead := gitIn(t, p.remote, "rev-parse", "main")

	rerun := replyJob()
	rerun.Prompt = "The pull request conflicts with main"
	p.api.jobs = append(p.api.jobs, rerun)
	_, err = p.runner.Next(ctx)
	require.NoError(t, err)

	require.Len(t, p.sandbox.specs, 2, "one agent run per job")
	agentSpec := p.sandbox.specs[1]
	assert.Contains(t, agentSpec.Stdin, "conflicts")
	assert.Contains(t, agentSpec.Stdin, "merge, not a rebase")
	gitIn(t, p.remote, "merge-base", "--is-ancestor", mainHead, branch)
	require.Len(t, p.api.done(), 2)
	assert.True(t, p.api.done()[1].succeeded)
	assert.Len(t, p.gh.opened, 2, "pushed to the same pull request")
}
