package jobloop_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

// advanceMain commits a file to the remote's default branch.
func advanceMain(t *testing.T, remote, name, content string) {
	t.Helper()
	work := t.TempDir()
	gitIn(t, work, "clone", remote, ".")
	require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(work, name)), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(work, name), []byte(content), 0o644))
	gitIn(t, work, "add", ".")
	gitIn(t, work, "-c", "user.name=a", "-c", "user.email=a@example.com",
		"commit", "-m", "main moves")
	gitIn(t, work, "push", "origin", "HEAD")
}

func TestABranchBehindMainGetsMainMergedBeforeTheAgentAndGates(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	n := 0
	var p *publishing
	p = newPublishing(t, func(_ context.Context, spec jobloop.SandboxSpec) (int, error) {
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
			return []byte(gatesConfig), nil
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

// resolveGeneratedStub runs the git side of the runner's regeneration for
// gen/agent-1.pb.go, writing what the generators would produce.
func resolveGeneratedStub(t *testing.T, spec jobloop.SandboxSpec, content string) {
	t.Helper()
	gitIn(t, spec.CloneDir, "checkout", "--theirs", "--", "gen/agent-1.pb.go")
	require.NoError(t, os.WriteFile(
		filepath.Join(spec.CloneDir, "gen", "agent-1.pb.go"),
		[]byte(content), 0o644))
	gitIn(t, spec.CloneDir, "add", "-A")
	gitIn(t, spec.CloneDir, "-c", "user.name=a", "-c", "user.email=a@e.com",
		"commit", "--no-edit", "-q")
}

// generatedConflictSandbox answers a pull request whose generated stub conflicts
// with main: the agent commits a generated stub and writes a passing outcome, and
// onRegen answers the runner's regeneration command (the sandbox cannot run the
// generators); gate answers a gate command when one is defined. It counts the
// agent's runs, not the closing retro.
func generatedConflictSandbox(
	t *testing.T,
	onRegen func(ctx context.Context, spec jobloop.SandboxSpec) int,
	gate func(command string) (int, bool),
) (func(context.Context, jobloop.SandboxSpec) (int, error), *int) {
	t.Helper()
	agentRuns := 0
	return func(ctx context.Context, spec jobloop.SandboxSpec) (int, error) {
		joined := strings.Join(spec.Command, " ")
		switch {
		case strings.Contains(joined, "git checkout --theirs"):
			return onRegen(ctx, spec), nil
		case strings.Contains(joined, "git merge --abort"):
			cmd := exec.CommandContext(ctx, spec.Command[0], spec.Command[1:]...)
			cmd.Dir = spec.CloneDir
			require.NoError(t, cmd.Run())
			return 0, nil
		case len(spec.Command) > 1 && spec.Command[0] == "bash":
			if gate != nil {
				if code, ok := gate(joined); ok {
					return code, nil
				}
			}
			return 0, nil
		case strings.Contains(spec.Stdin, "List repeatable friction"):
			return 0, nil // the closing retro
		}
		agentRuns++
		_, _ = fmt.Fprintln(spec.Log, `{"type":"system","session_id":"sess-9"}`)
		commitFile(spec.CloneDir, fmt.Sprintf("gen/agent-%d.pb.go", agentRuns), "mine")
		_ = os.WriteFile(filepath.Join(spec.OutcomeDir, "outcome.md"),
			[]byte("Did it"+passAll), 0o644)
		return 0, nil
	}, &agentRuns
}

// conflictStatuses answers a pull request that conflicts once and then merges.
func conflictStatuses() []jobloop.PullStatus {
	return []jobloop.PullStatus{
		{State: jobloop.PullOpen, HeadSHA: "", CI: jobloop.CISuccess, Failed: nil,
			Conflict: true, NoChecks: false},
		{State: jobloop.PullMerged, HeadSHA: "", CI: "", Failed: nil,
			Conflict: false, NoChecks: false},
	}
}

// conflictingPR is a job whose pull request conflicts with main the first time
// its status is read, so the runner meets the conflict before the merge poll.
func conflictingPR(
	t *testing.T,
	sandbox func(context.Context, jobloop.SandboxSpec) (int, error),
) *publishing {
	t.Helper()
	p := newPublishing(t, sandbox)
	p.sandbox.realSync = true
	p.gh.head = cloneHead(t, p)
	p.gh.statuses = conflictStatuses()
	advanced := false
	p.gh.onRead = func() {
		if !advanced {
			advanced = true
			advanceMain(t, p.remote, "gen/agent-1.pb.go", "theirs")
		}
	}
	return p
}

// conflictFeedback is the agent prompt carrying the pull request conflict, which
// is not the closing retro's.
func conflictFeedback(p *publishing) string {
	for _, s := range p.sandbox.specs {
		if strings.Contains(s.Stdin, "conflicts with main") &&
			!strings.Contains(s.Stdin, "List repeatable friction") {
			return s.Stdin
		}
	}
	return ""
}

func TestAGeneratedStubConflictOnThePullRequestIsResolvedByTheRunner(t *testing.T) {
	t.Parallel()
	sandbox, agentRuns := generatedConflictSandbox(t, func(
		_ context.Context, spec jobloop.SandboxSpec,
	) int {
		resolveGeneratedStub(t, spec, "merged")
		return 0
	}, nil)
	p := conflictingPR(t, sandbox)

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	assert.Equal(t, 1, *agentRuns, "the agent never woke again")
	got := p.api.done()[0]
	assert.True(t, got.succeeded, got.outcome)
	assert.Empty(t, jobloop.RetriesOf(got.end),
		"resolving the conflict is not an agent retry")
	assert.Contains(t, strings.Join(p.api.noted(), "\n"),
		"regenerated the generated stubs")
	assert.NotEmpty(t, gitIn(t, p.remote, "log", "--merges", "-1", "--format=%H", branch),
		"the base is merged in")
	assert.Equal(t, "merged", gitIn(t, p.remote, "show", branch+":gen/agent-1.pb.go"),
		"the regenerated stub is pushed")
}

func TestAGeneratedStubConflictTheRunnerCannotRegenerateGoesToTheAgent(t *testing.T) {
	t.Parallel()
	sandbox, agentRuns := generatedConflictSandbox(t, func(
		_ context.Context, _ jobloop.SandboxSpec,
	) int {
		return 1 // the generators fail
	}, nil)
	p := conflictingPR(t, sandbox)

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	assert.Equal(t, 2, *agentRuns, "the agent is handed the conflict")
	feedback := conflictFeedback(p)
	require.NotEmpty(t, feedback, "the agent was told to resolve the conflict")
	assert.Contains(t, feedback, "merge, not a rebase")
	for _, s := range p.sandbox.specs {
		assert.NoFileExists(t, filepath.Join(s.CloneDir, ".git", "MERGE_HEAD"),
			"the aborted merge leaves a clean tree")
	}
	assert.True(t, p.api.done()[0].succeeded)
}

func TestAGeneratedStubConflictThatFailsAGateGoesToTheAgent(t *testing.T) {
	t.Parallel()
	gateRuns := 0
	sandbox, agentRuns := generatedConflictSandbox(t, func(
		_ context.Context, spec jobloop.SandboxSpec,
	) int {
		resolveGeneratedStub(t, spec, "merged")
		return 0
	}, func(command string) (int, bool) {
		if !strings.Contains(command, "make test") {
			return 0, false
		}
		gateRuns++
		if gateRuns == 2 {
			return 1, true // the gate first fails on the regenerated tree
		}
		return 0, true
	})
	p := conflictingPR(t, sandbox)
	p.runner.Git.Run = func(
		ctx context.Context, dir string, args ...string,
	) ([]byte, error) {
		if len(args) > 0 && args[0] == "cat-file" {
			return []byte(`{"dod":{"commands":["make test"]}}`), nil
		}
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		return cmd.CombinedOutput()
	}

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	assert.Equal(t, 2, *agentRuns, "the agent is handed the gate failure")
	assert.Contains(t, conflictFeedback(p), "make test")
	assert.True(t, p.api.done()[0].succeeded)
}

func TestAFailedPushOfTheResolvedMergeGoesToTheAgent(t *testing.T) {
	t.Parallel()
	sandbox, agentRuns := generatedConflictSandbox(t, func(
		_ context.Context, spec jobloop.SandboxSpec,
	) int {
		resolveGeneratedStub(t, spec, "merged")
		return 0
	}, nil)
	p := conflictingPR(t, sandbox)
	pushes := 0
	push := p.runner.Git.RunWithEnv
	p.runner.Git.RunWithEnv = func(
		ctx context.Context, dir string, env []string, args ...string,
	) ([]byte, error) {
		if len(args) > 4 && args[4] == "push" {
			pushes++
			if pushes == 2 {
				return nil, errors.New("push refused")
			}
		}
		return push(ctx, dir, env, args...)
	}

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	assert.Equal(t, 2, *agentRuns, "the agent is handed the push failure")
	assert.Contains(t, conflictFeedback(p), "pushing it failed")
	assert.True(t, p.api.done()[0].succeeded)
}

func TestSyncScriptFetchesTheBaseInsideTheSandbox(t *testing.T) {
	t.Parallel()
	assert.True(t, strings.HasPrefix(jobloop.SyncScriptForTest(),
		`git fetch --quiet origin "$1"`))
}
