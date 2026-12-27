package jobloop_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

const claudeToken = "sk-ant-oat01-a-long-enough-setup-token-value"

func proxyOK(
	*jobloop.ClaimedJob, []jobloop.MCPServer, []jobloop.CredentialRoute,
) (jobloop.ProxyListener, error) {
	return &fakeProxy{gateway: new(string), err: nil, port: nil, onStop: func() {}}, nil
}

func TestAClaudeJobGetsItsTokenItsAuthorAndItsOwnProxy(t *testing.T) {
	t.Parallel()
	job := newJob()
	job.MCPClientID = "agent-0123abcd"
	env := newEnv(t, writes("Done.", 0), job)
	env.runner.ClaudeToken = func() (string, error) { return claudeToken, nil }
	env.runner.AuthorEmail = "123+factory[bot]@users.noreply.github.com"
	var proxiedFor string
	env.runner.Proxy = func(
		j *jobloop.ClaimedJob, _ []jobloop.MCPServer, _ []jobloop.CredentialRoute,
	) (jobloop.ProxyListener, error) {
		proxiedFor = j.ID
		return proxyOK(j, nil, nil)
	}

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	spec := env.sandbox.specs[0]
	assert.Equal(t, claudeToken, spec.Env["CLAUDE_CODE_OAUTH_TOKEN"])
	assert.Equal(t, "agent-0123abcd", spec.Env["GIT_AUTHOR_NAME"])
	assert.Equal(t, "agent-0123abcd", spec.Env["GIT_COMMITTER_NAME"])
	for _, k := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		assert.Equal(t, "123+factory[bot]@users.noreply.github.com", spec.Env[k], k)
	}
	assert.Equal(t, jobID, proxiedFor)
	assert.NotNil(t, spec.Proxy)
}

func TestACommitAuthorFallsBackWhenTheJobHasNoAccountOrEmailIsUnset(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writes("Done.", 0), newJob())
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	spec := env.sandbox.specs[0]
	assert.Equal(t, "factory", spec.Env["GIT_AUTHOR_NAME"])
	assert.Equal(t, jobloop.DefaultBotEmail, spec.Env["GIT_AUTHOR_EMAIL"])
	assert.NotContains(t, spec.Env, "CLAUDE_CODE_OAUTH_TOKEN", "no token source, none set")
	assert.Nil(t, spec.Proxy)
}

func TestAnOpenCodeJobDoesNotGetTheClaudeToken(t *testing.T) {
	t.Parallel()
	job := newJob()
	env := newEnv(t, writesOpenCode("Done."), job)
	env.runner.ClaudeToken = func() (string, error) { return claudeToken, nil }
	env.runner.Harness = jobloop.OpenCode{Model: "vendor/model", Provider: ""}

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.NotContains(t, env.sandbox.specs[0].Env, "CLAUDE_CODE_OAUTH_TOKEN")
}

func TestAMissingClaudeTokenRefusesTheClaim(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writes("Done.", 0), newJob())
	env.runner.ClaudeToken = func() (string, error) {
		return "", errors.New("secret not stored: claude")
	}

	claimed, err := env.runner.Next(context.Background())
	require.ErrorContains(t, err, "secret not stored: claude")
	assert.False(t, claimed)
	assert.Empty(t, env.api.done(), "the task was not used up")
	assert.Empty(t, env.sandbox.specs, "nothing started")
}

func TestAMissingOpenRouterKeyRefusesAnOpenCodeClaim(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writesOpenCode("Done."), newJob())
	env.runner.Harness = jobloop.OpenCode{Model: "vendor/model", Provider: ""}
	env.runner.OpenRouterKey = func() (string, error) {
		return "", errors.New("secret not stored: openrouter")
	}

	claimed, err := env.runner.Next(context.Background())
	require.ErrorContains(t, err, "secret not stored: openrouter")
	assert.False(t, claimed)
	assert.Empty(t, env.api.done())
}

func TestAStoredOpenRouterKeyLetsAnOpenCodeJobClaim(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writesOpenCode("Done."), newJob())
	env.runner.Harness = jobloop.OpenCode{Model: "vendor/model", Provider: ""}
	env.runner.OpenRouterKey = func() (string, error) { return "sk-or-key", nil }

	claimed, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.True(t, claimed)
}

func TestAProxyThatCannotBeBuiltFailsTheJob(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writes("Done.", 0), newJob())
	env.runner.Proxy = func(
		*jobloop.ClaimedJob, []jobloop.MCPServer, []jobloop.CredentialRoute,
	) (jobloop.ProxyListener, error) {
		return nil, errors.New("no key")
	}

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.False(t, got.succeeded)
	assert.Contains(t, got.outcome, "Could not prepare the egress proxy")
	assert.Empty(t, env.sandbox.specs)
}

func TestTheClaudeTokenNeverReachesTheOutcome(t *testing.T) {
	t.Parallel()
	env := newEnv(t, writes("I used "+claudeToken+" to log in.", 0), newJob())
	env.runner.ClaudeToken = func() (string, error) { return claudeToken, nil }
	env.runner.Proxy = proxyOK

	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)

	got := env.api.done()[0]
	assert.Contains(t, got.outcome, "the outcome contains a credential value")
	assert.NotContains(t, got.outcome, claudeToken)
}
