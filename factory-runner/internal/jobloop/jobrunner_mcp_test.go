package jobloop_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

func TestAJobGetsTheDeviceMCPServersAndTheirNames(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writes("Done.", 0), newJob())
	var given []jobloop.MCPServer
	env.runner.MCP = func() ([]jobloop.MCPServer, []string, error) {
		return []jobloop.MCPServer{{Name: "posthog", URL: "", Token: nil, Rejected: nil},
			{Name: "linear", URL: "", Token: nil, Rejected: nil}}, nil, nil
	}
	env.runner.Proxy = func(
		j *jobloop.ClaimedJob, servers []jobloop.MCPServer, _ []jobloop.CredentialRoute,
	) (jobloop.ProxyListener, error) {
		given = servers
		return proxyOK(j, nil, nil)
	}

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	assert.Len(t, given, 2)
	assert.Equal(t, "linear posthog", env.sandbox.specs[0].Env[jobloop.MCPServersEnv])
	assert.NotContains(t, env.api.done()[0].outcome, "not signed in")
}

func TestAJobWithoutDeviceMCPServersNamesNone(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writes("Done.", 0), newJob())
	env.runner.Proxy = proxyOK

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.NotContains(t, env.sandbox.specs[0].Env, jobloop.MCPServersEnv)
}

func TestAServerThatIsNotSignedInIsNamedInTheOutcomeAndTheJobRuns(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writes("Done.", 0), newJob())
	env.runner.MCP = func() ([]jobloop.MCPServer, []string, error) {
		return nil, []string{"posthog"}, nil
	}
	env.runner.Proxy = proxyOK

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.True(t, got.succeeded)
	assert.Contains(t, got.outcome, "not signed in")
	assert.Contains(t, got.outcome, "posthog")
	assert.NotContains(t, env.sandbox.specs[0].Env, jobloop.MCPServersEnv)
}

func TestAnUnreadableDeviceConfigIsReportedAndTheJobRuns(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writes("Done.", 0), newJob())
	env.runner.MCP = func() ([]jobloop.MCPServer, []string, error) {
		return nil, nil, errors.New("config.toml: unknown setting")
	}
	env.runner.Proxy = proxyOK

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.True(t, got.succeeded)
	assert.Contains(t, got.outcome, "MCP servers could not be read")
}

func TestAServerThatIsNotSignedInIsAlertedOnceNotNotedOnEachJob(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writes("Done.", 0), newJob(), newJob())
	env.runner.MCP = func() ([]jobloop.MCPServer, []string, error) {
		return nil, []string{"sentry"}, nil
	}
	env.runner.Proxy = proxyOK
	var alerts []string
	env.runner.Alert = func(msg string) { alerts = append(alerts, msg) }

	for range 2 {
		_, err := env.runner.Next(context.Background())
		require.NoError(t, err)
	}

	require.Len(t, alerts, 1)
	assert.Contains(t, alerts[0], "sentry")
	for _, done := range env.api.done() {
		assert.NotContains(t, done.outcome, "not signed in")
	}
}
