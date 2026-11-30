package runner_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

// advanceMain commits a file to the remote's default branch.
func advanceMain(t *testing.T, remote, name, content string) {
	t.Helper()
	work := t.TempDir()
	gitIn(t, work, "clone", remote, ".")
	require.NoError(t, os.WriteFile(filepath.Join(work, name), []byte(content), 0o644))
	gitIn(t, work, "add", ".")
	gitIn(t, work, "-c", "user.name=a", "-c", "user.email=a@example.com",
		"commit", "-m", "main moves")
	gitIn(t, work, "push", "origin", "HEAD")
}

func TestABranchBehindMainGetsMainMergedBeforeTheAgentAndGates(t *testing.T) {
	env := newEnv(t, laterJob(writes("First.", 0)), newJob())
	env.sandbox.realSync = true
	ranFirstJob(t, env)
	advanceMain(t, env.remote, "main-only.txt", "new")
	rerun := replyJob()
	rerun.ResumeSessionID = ""
	env.api.jobs = append(env.api.jobs, rerun)

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	clone := env.sandbox.specs[1].CloneDir
	assert.FileExists(t, filepath.Join(clone, "main-only.txt"), "main was merged")
	assert.FileExists(t, filepath.Join(clone, "agent.txt"), "the earlier work stays")
	assert.Equal(t, "", gitIn(t, clone, "status", "--porcelain"))
	assert.NotContains(t, env.sandbox.specs[len(env.sandbox.specs)-1].Stdin,
		"conflicts")
	assert.True(t, env.api.done()[1].succeeded)
}

func TestAFreshJobMergesMainThatLandedWhileTheVMStarted(t *testing.T) {
	env := newEnv(t, writes("First.", 0), newJob())
	env.sandbox.realSync = true
	clone := filepath.Join(env.dir, "jobs", jobID, "clone")
	// Advance the remote at the base fetch that follows the clone, standing in for
	// a PR that lands on main while the job's VM is starting. The clone's own
	// creation is earlier, so only the pre-agent fetch sees the clone.
	moved := false
	env.runner.Git.Run = func(
		ctx context.Context, dir string, args ...string,
	) ([]byte, error) {
		if !moved && len(args) >= 2 && args[0] == "remote" && args[1] == "update" {
			if _, err := os.Stat(filepath.Join(clone, ".git")); err == nil {
				moved = true
				advanceMain(t, env.remote, "main-only.txt", "new")
			}
		}
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		return cmd.CombinedOutput()
	}

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	require.True(t, moved, "the base is fetched before the agent runs")
	assert.FileExists(t, filepath.Join(clone, "main-only.txt"),
		"main landed while the VM started and was merged before the agent")
	assert.FileExists(t, filepath.Join(clone, "agent.txt"), "the agent's work stays")
	assert.Equal(t, "", gitIn(t, clone, "status", "--porcelain"))
	assert.NotContains(t, env.sandbox.specs[0].Stdin, "conflicts")
	assert.True(t, env.api.done()[0].succeeded)
}

func TestAConflictWithMainIsHandedToTheAgentWithTheTreeClean(t *testing.T) {
	env := newEnv(t, laterJob(writes("First.", 0)), newJob())
	env.sandbox.realSync = true
	ranFirstJob(t, env)
	advanceMain(t, env.remote, "agent.txt", "main's version")
	rerun := replyJob()
	rerun.ResumeSessionID = ""
	env.api.jobs = append(env.api.jobs, rerun)

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	agentPrompt := env.sandbox.specs[1].Stdin
	assert.Contains(t, agentPrompt, "merging origin/main")
	assert.Contains(t, agentPrompt, "conflicts")
	clone := env.sandbox.specs[1].CloneDir
	assert.NoFileExists(t, filepath.Join(clone, ".git", "MERGE_HEAD"))
}

func TestAGateRunConflictingWithMainGoesBackToTheAgentAsFeedback(t *testing.T) {
	n := 0
	var p *publishing
	p = newPublishing(t, func(_ context.Context, spec runner.SandboxSpec) (int, error) {
		if len(spec.Command) > 1 && spec.Command[0] == "bash" {
			return 0, nil
		}
		n++
		code := agentRuns("Try"+passAll, true)(n, spec)
		if n == 1 {
			// Checked, unlike commitFile: a silently failed commit would leave
			// nothing to conflict and the gate would pass on one agent run.
			require.NoError(t, os.WriteFile(
				filepath.Join(spec.CloneDir, "clash.txt"), []byte("mine"), 0o644))
			gitIn(t, spec.CloneDir, "add", "-A")
			gitIn(t, spec.CloneDir, "commit", "-m", "work on clash.txt")
			advanceMain(t, p.remote, "clash.txt", "theirs")
		} else {
			gitIn(t, spec.CloneDir, "-c", "user.name=a", "-c", "user.email=a@e.com",
				"merge", "-s", "ours", "--no-edit", "origin/main")
		}
		return code, nil
	})
	p.sandbox.realSync = true
	p.runner.Git.Run = func(
		ctx context.Context, dir string, args ...string,
	) ([]byte, error) {
		if len(args) > 0 && args[0] == "cat-file" {
			return []byte("* | make lint\n"), nil
		}
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		return cmd.CombinedOutput()
	}

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	var prompts []string
	for _, s := range p.sandbox.specs {
		if len(s.Command) > 0 && s.Command[0] != "bash" {
			prompts = append(prompts, s.Stdin)
		}
	}
	require.GreaterOrEqual(t, len(prompts), 2)
	assert.Contains(t, prompts[1], "merging origin/main")
	assert.True(t, p.api.done()[0].succeeded)
}
