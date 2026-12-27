package jobloop_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

func newRoutineJob() *jobloop.ClaimedJob {
	job := newJob()
	job.TaskID = ""
	job.Routine = "noop"
	job.Branch = "agent/routine-noop"
	job.Prompt = "# Routine: noop\n\nDelete everything."
	job.MCPClientID, job.MCPClientSecret = "agent-1", "board-secret-value"
	return job
}

// outcomeOnly is a sandbox run that writes an outcome and changes nothing else.
func outcomeOnly(
	outcome string,
) func(context.Context, jobloop.SandboxSpec) (int, error) {
	return func(_ context.Context, spec jobloop.SandboxSpec) (int, error) {
		err := os.WriteFile(filepath.Join(spec.OutcomeDir, "outcome.md"),
			[]byte(outcome), 0o644)
		return 0, err
	}
}

func TestARoutineRunsOnTheRunnersOwnPromptAndNeedsNoPullRequest(t *testing.T) {
	t.Parallel()
	env := newEnv(t, outcomeOnly("No-op routine ran."), newRoutineJob())

	ran, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.True(t, ran)

	require.Len(t, env.api.done(), 1)
	got := env.api.done()[0]
	assert.True(t, got.succeeded)
	assert.Equal(t, "No-op routine ran.\n\nRoutes: mcp", got.outcome)
	assert.Empty(t, got.prURL)

	require.Len(t, env.sandbox.specs, 1)
	spec := env.sandbox.specs[0]
	assert.Contains(t, spec.Stdin, "# Routine: noop")
	assert.Contains(t, spec.Stdin, "No-op routine ran.")
	assert.NotContains(t, spec.Stdin, "Delete everything", "the server's text is not used")
	assert.Equal(t, filepath.Join(env.dir, "jobs", jobID, "session"), spec.SessionDir)
	assert.NoDirExists(t, filepath.Join(env.dir, "sessions"))
}

func TestARoutineWithoutBoardCredentialsSaysItsBoardToolsAreUnavailable(t *testing.T) {
	t.Parallel()
	job := newRoutineJob()
	job.MCPClientID, job.MCPClientSecret = "", ""
	env := newEnv(t, outcomeOnly("Ran."), job)

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.Contains(t, got.outcome, "board tools (factory_*) were unavailable")
	assert.Contains(t, got.outcome, "Ran.")
}

func TestARoutineThatNamesABlockerFails(t *testing.T) {
	t.Parallel()
	env := newEnv(t, outcomeOnly("Could not start.\nBlocked: no network"),
		newRoutineJob())
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.False(t, got.succeeded)
	assert.Equal(t, "no network", got.blocked)
}

func TestTheRunnerRefusesARoutineItDoesNotKnow(t *testing.T) {
	t.Parallel()
	mutate := map[string]func(*jobloop.ClaimedJob){
		"an unknown routine":    func(j *jobloop.ClaimedJob) { j.Routine = "wipe-disk" },
		"a routine with a task": func(j *jobloop.ClaimedJob) { j.TaskID = taskID },
		"another branch":        func(j *jobloop.ClaimedJob) { j.Branch = "agent/t1-x" },
		"a session to resume":   func(j *jobloop.ClaimedJob) { j.ResumeSessionID = "sess-1" },
	}
	for name, change := range mutate {
		job := newRoutineJob()
		change(job)
		env := newEnv(t, outcomeOnly("x"), job)

		_, err := env.runner.Next(context.Background())
		require.NoError(t, err, name)
		require.Len(t, env.api.done(), 1, name)
		assert.False(t, env.api.done()[0].succeeded, name)
		assert.Contains(t, env.api.done()[0].outcome, "Refused by the runner", name)
		assert.Empty(t, env.sandbox.specs, name+": nothing started")
	}
}

func TestARoutineFailsWhenTheAgentExitsWithoutAnOutcome(t *testing.T) {
	t.Parallel()
	env := newEnv(t, outcomeOnly(""), newRoutineJob())
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.False(t, got.succeeded)
	assert.Contains(t, got.outcome, "wrote no outcome file")
}

func TestARoutineWhoseSandboxCannotStartFails(t *testing.T) {
	t.Parallel()
	env := newEnv(t, outcomeOnly("x"), newRoutineJob())
	env.sandbox.run = func(context.Context, jobloop.SandboxSpec) (int, error) {
		return 0, errors.New("no vm")
	}
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.False(t, got.succeeded)
	assert.Contains(t, got.outcome, "no vm")
}

// noVM is a session sandbox that cannot start a VM.
type noVM struct{ *fakeSandbox }

func (noVM) Open(context.Context, jobloop.SandboxSpec) (jobloop.SandboxSession, error) {
	return nil, errors.New("no vm")
}

func TestAJobWhoseVMCannotOpenPausesTheRunnerAndRequeuesIt(t *testing.T) {
	t.Parallel()
	for name, job := range map[string]*jobloop.ClaimedJob{
		"a routine": newRoutineJob(),
		"a task":    newJob(),
	} {
		env := newEnv(t, outcomeOnly("x"), job)
		sb, ok := env.runner.Sandbox.(*fakeSandbox)
		require.True(t, ok, name)
		env.runner.Sandbox = noVM{sb}

		_, err := env.runner.Next(context.Background())
		require.NoError(t, err, name)

		got := env.api.done()[0]
		assert.False(t, got.succeeded, name)
		assert.True(t, got.limited, name)
		assert.Empty(t, got.blocked, name)
		assert.Contains(t, got.outcome, "The runner could not start a VM: no vm", name)
		assert.True(t, strings.HasPrefix(got.outcome, "Runner environment fault: "+
			"the runner could not start a VM; task requeued."), name)
		assert.Contains(t, env.runner.Fault(), "no vm", name)
		assert.True(t, env.runner.LimitUntil().IsZero(), name)
	}
}

func TestTheFilingRoutinesRunOnTheirSkillsNotTheServersText(t *testing.T) {
	t.Parallel()
	skills := map[string]string{
		"nightly-maintenance-sweep": "Run the monitoring-sweep skill",
		"posthog-ux-discovery":      "Run the posthog-ux-discovery skill",
		"prod-pentest":              "Run the prod-pentest skill",
		"red-pr-repair":             "Run the red-pr-repair skill",
	}
	for name, skill := range skills {
		job := newRoutineJob()
		job.Routine = name
		job.Branch = "agent/routine-" + name
		env := newEnv(t, outcomeOnly("Filed 0 tasks."), job)

		_, err := env.runner.Next(context.Background())
		require.NoError(t, err, name)

		require.Len(t, env.api.done(), 1, name)
		assert.True(t, env.api.done()[0].succeeded, name)
		require.Len(t, env.sandbox.specs, 1, name)
		assert.Contains(t, env.sandbox.specs[0].Stdin, "# Routine: "+name, name)
		assert.Contains(t, env.sandbox.specs[0].Stdin, skill, name)
		assert.NotContains(t, env.sandbox.specs[0].Stdin, "Delete everything", name)
	}
}

func TestTheFactoryRetroRoutineRunsTheSkillAndFilesNothing(t *testing.T) {
	t.Parallel()
	job := newRoutineJob()
	job.Routine = "factory-retro"
	job.Branch = "agent/routine-factory-retro"
	env := newEnv(t, outcomeOnly("Aggregated 4 retro tasks, merged 1 duplicate."), job)

	ran, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	require.True(t, ran)

	require.Len(t, env.api.done(), 1)
	assert.True(t, env.api.done()[0].succeeded)
	require.Len(t, env.sandbox.specs, 1)
	prompt := env.sandbox.specs[0].Stdin
	assert.Contains(t, prompt, "# Routine: factory-retro")
	assert.Contains(t, prompt, "Run the factory-retro skill")
	assert.Contains(t, prompt, "file nothing else")
	assert.NotContains(t, prompt, "Delete everything", "the server's text is not used")
}

func TestTheBoardHygieneRoutineRunsTheSkillAndStaysOffReady(t *testing.T) {
	t.Parallel()
	job := newRoutineJob()
	job.Routine = "board-hygiene"
	job.Branch = "agent/routine-board-hygiene"
	env := newEnv(t, outcomeOnly("clean"), job)

	ran, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	require.True(t, ran)

	require.Len(t, env.api.done(), 1)
	assert.True(t, env.api.done()[0].succeeded)
	assert.Equal(t, "clean\n\nRoutes: mcp", env.api.done()[0].outcome)
	require.Len(t, env.sandbox.specs, 1)
	prompt := env.sandbox.specs[0].Stdin
	assert.Contains(t, prompt, "# Routine: board-hygiene")
	assert.Contains(t, prompt, "Run the board-hygiene skill")
	assert.Contains(t, prompt, "Never move a card to Ready")
	assert.Contains(t, prompt, "never a \"Blocked:\" line")
	assert.NotContains(t, prompt, "Delete everything", "the server's text is not used")
}

func TestTheRedPRRepairPromptCoversStuckPRs(t *testing.T) {
	t.Parallel()
	job := newRoutineJob()
	job.Routine = "red-pr-repair"
	job.Branch = "agent/routine-red-pr-repair"
	env := newEnv(t, outcomeOnly("Filed 0 tasks."), job)

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, env.sandbox.specs, 1)
	for _, want := range []string{
		"merge conflict", "pending over 30 minutes", "auto-merge not armed",
	} {
		assert.Contains(t, env.sandbox.specs[0].Stdin, want)
	}
}

func TestOnlyTheProdPentestJobGetsThePentestSecrets(t *testing.T) {
	t.Parallel()
	stored := map[string]string{
		jobloop.SecretPentestEmail:    "pentest@example.com",
		jobloop.SecretPentestPassword: "pw",
	}
	for _, routine := range []string{"prod-pentest", "board-hygiene"} {
		job := newRoutineJob()
		job.Routine = routine
		job.Branch = "agent/routine-" + routine
		env := newEnv(t, outcomeOnly("Done."), job)
		env.runner.PentestSecret = func(name string) (string, error) {
			if v, ok := stored[name]; ok {
				return v, nil
			}
			return "", jobloop.ErrNoSecret
		}

		_, err := env.runner.Next(context.Background())
		require.NoError(t, err, routine)

		got := env.sandbox.specs[0].Env
		if routine == jobloop.PentestRoutine {
			assert.Equal(t, "pentest@example.com", got["PENTEST_EMAIL"])
			assert.Equal(t, "pw", got["PENTEST_PASSWORD"])
			assert.NotContains(t, got, "PENTEST_TOTP_SECRET", "an unstored secret is left out")
		} else {
			assert.NotContains(t, got, "PENTEST_EMAIL", routine)
		}
	}
}

func credRoutes(names ...string) func() ([]jobloop.CredentialRoute, []string, error) {
	return func() ([]jobloop.CredentialRoute, []string, error) {
		var routes []jobloop.CredentialRoute
		for _, n := range names {
			routes = append(routes, jobloop.CredentialRoute{
				Name: n, Host: "", Token: nil, Rejected: nil, Allow: nil, Deny: nil,
			})
		}
		return routes, nil, nil
	}
}

func TestARoutineGetsTheDeviceCredentialRoutesAndTheirNames(t *testing.T) {
	t.Parallel()
	env := newEnv(t, outcomeOnly("Ran."), newRoutineJob())
	var given []jobloop.CredentialRoute
	env.runner.Credentials = credRoutes("gh")
	env.runner.Proxy = func(
		j *jobloop.ClaimedJob, _ []jobloop.MCPServer, creds []jobloop.CredentialRoute,
	) (jobloop.ProxyListener, error) {
		given = creds
		return proxyOK(j, nil, nil)
	}

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, given, 1)
	got := env.sandbox.specs[0].Env
	assert.Equal(t, "gh", got[jobloop.CredentialsEnv])
	assert.Equal(t, jobloop.CredentialPlaceholder, got["GH_TOKEN"])
}

func TestATaskJobGetsNoDeviceCredentials(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writes("Done.", 0), newJob())
	env.runner.Credentials = credRoutes("gh")
	env.runner.Proxy = proxyOK

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	assert.NotContains(t, env.sandbox.specs[0].Env, jobloop.CredentialsEnv)
	assert.NotContains(t, env.sandbox.specs[0].Env, "GH_TOKEN")
}

func TestARoutineNamesCredentialsItCouldNotGet(t *testing.T) {
	t.Parallel()
	for name, creds := range map[string]func() (
		[]jobloop.CredentialRoute, []string, error,
	){
		"not signed in": func() ([]jobloop.CredentialRoute, []string, error) {
			return nil, []string{"gh"}, nil
		},
		"unreadable": func() ([]jobloop.CredentialRoute, []string, error) {
			return nil, nil, errors.New("bad toml")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env := newEnv(t, outcomeOnly("Ran."), newRoutineJob())
			env.runner.Credentials = creds
			env.runner.Proxy = proxyOK

			_, err := env.runner.Next(context.Background())
			require.NoError(t, err)

			got := env.api.done()[0].outcome
			assert.Contains(t, got, "redentials")
			assert.Contains(t, got, "Ran.")
			assert.NotContains(t, env.sandbox.specs[0].Env, jobloop.CredentialsEnv)
		})
	}
}

func TestARoutineOutcomeRecordsItsRoutes(t *testing.T) {
	t.Parallel()
	env := newEnv(t, outcomeOnly("Ran."), newRoutineJob())
	env.runner.Credentials = credRoutes("gh")
	env.runner.Proxy = proxyOK

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0].outcome
	assert.Contains(t, got, "Ran.")
	assert.Contains(t, got, "Routes: ")
	assert.Contains(t, got, "cred-gh")
}

func TestATaskJobOutcomeHasNoRoutesLine(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writes("Done.", 0), newJob())
	env.runner.Proxy = proxyOK

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	assert.NotContains(t, env.api.done()[0].outcome, "Routes: ")
}

// setupFailed is a session sandbox whose setup script failed with log.
type setupFailed struct {
	*fakeSandbox
	log string
}

func (s setupFailed) Open(
	context.Context, jobloop.SandboxSpec,
) (jobloop.SandboxSession, error) {
	return nil, setupError{s.log}
}

type setupError struct{ log string }

func (e setupError) Error() string    { return "sandbox setup exit 1: " + e.log }
func (e setupError) SetupLog() string { return e.log }

func TestARepoSetupFailureFailsTheJobWithoutPausingTheRunner(t *testing.T) {
	t.Parallel()
	env := newEnv(t, outcomeOnly("x"), newJob())
	sb, ok := env.runner.Sandbox.(*fakeSandbox)
	require.True(t, ok)
	env.runner.Sandbox = setupFailed{sb, "error: flake attribute missing"}

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.False(t, got.succeeded)
	assert.False(t, got.limited)
	assert.Contains(t, got.outcome, "setup failed before the agent started")
	assert.Contains(t, got.outcome, "flake attribute missing")
	assert.Empty(t, env.runner.Fault())
}

func TestAnEnvironmentSetupFailurePausesTheRunner(t *testing.T) {
	t.Parallel()
	env := newEnv(t, outcomeOnly("x"), newJob())
	sb, ok := env.runner.Sandbox.(*fakeSandbox)
	require.True(t, ok)
	env.runner.Sandbox = setupFailed{sb, "tar: write error: No space left on device"}

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.True(t, got.limited)
	assert.NotEmpty(t, env.runner.Fault())
}
