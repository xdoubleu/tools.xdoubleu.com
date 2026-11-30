package acptest_test

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/acp"
	"tools.xdoubleu.com/wardcase/acp/acptest"
)

func TestTheScriptedAgentRecordsTheAnswerToItsPermissionRequest(t *testing.T) {
	toAgentR, toAgentW := io.Pipe()
	toClientR, toClientW := io.Pipe()
	agent := acptest.New()
	go agent.Serve(context.Background(), toAgentR, toClientW)
	client := acp.NewClient(toClientR, toAgentW, nil)
	go func() { _ = client.Serve(context.Background()) }()
	defer toAgentW.Close()

	ctx := context.Background()
	require.NoError(t, client.Initialize(ctx))
	id, err := client.NewSession(ctx, "/work")
	require.NoError(t, err)
	reason, err := client.Prompt(ctx, id, "hi")
	require.NoError(t, err)
	assert.Equal(t, "end_turn", reason)
	assert.Equal(t, []string{"hi"}, agent.Prompts())
	assert.Len(t, agent.Outcomes(), 1)

	go func() { _, _ = client.Prompt(ctx, id, "wait") }()
	require.Eventually(t, func() bool { return len(agent.Prompts()) == 2 },
		time.Second, time.Millisecond)
	require.NoError(t, client.Cancel(id))
}

func TestTheScriptedAgentRefusesASessionUntilAuthenticated(t *testing.T) {
	toAgentR, toAgentW := io.Pipe()
	toClientR, toClientW := io.Pipe()
	agent := acptest.New()
	agent.RequireAuth = true
	go agent.Serve(context.Background(), toAgentR, toClientW)
	client := acp.NewClient(toClientR, toAgentW, nil)
	go func() { _ = client.Serve(context.Background()) }()
	defer toAgentW.Close()

	ctx := context.Background()
	require.NoError(t, client.Initialize(ctx))
	_, err := client.NewSession(ctx, "/work")

	require.NoError(t, err)
	assert.Equal(t, "api-key", agent.AuthenticatedWith())
}

func TestTheScriptedAgentAnswersPromptsWithItsLimitError(t *testing.T) {
	toAgentR, toAgentW := io.Pipe()
	toClientR, toClientW := io.Pipe()
	agent := acptest.New()
	agent.LimitError = "usage limit reached"
	go agent.Serve(context.Background(), toAgentR, toClientW)
	client := acp.NewClient(toClientR, toAgentW, nil)
	go func() { _ = client.Serve(context.Background()) }()
	defer toAgentW.Close()

	ctx := context.Background()
	require.NoError(t, client.Initialize(ctx))
	id, err := client.NewSession(ctx, "/work")
	require.NoError(t, err)
	_, err = client.Prompt(ctx, id, "hi")
	require.ErrorContains(t, err, "usage limit reached")
}

func TestTheScriptedAgentServesTheReopenMethodsItAdvertises(t *testing.T) {
	for _, tc := range []struct {
		name         string
		load, resume bool
		reopen       func(*acp.Client, context.Context) error
		method       string
	}{
		{"load", true, false, func(c *acp.Client, ctx context.Context) error {
			return c.LoadSession(ctx, "old", "/work")
		}, acp.MethodSessionLoad},
		{"resume", false, true, func(c *acp.Client, ctx context.Context) error {
			return c.ResumeSession(ctx, "old", "/work")
		}, acp.MethodSessionResume},
	} {
		t.Run(tc.name, func(t *testing.T) {
			toAgentR, toAgentW := io.Pipe()
			toClientR, toClientW := io.Pipe()
			agent := acptest.New()
			agent.CanLoad, agent.CanResume = tc.load, tc.resume
			go agent.Serve(context.Background(), toAgentR, toClientW)
			client := acp.NewClient(toClientR, toAgentW, nil)
			go func() { _ = client.Serve(context.Background()) }()
			defer toAgentW.Close()

			ctx := context.Background()
			require.NoError(t, client.Initialize(ctx))
			require.NoError(t, tc.reopen(client, ctx))
			assert.Equal(t, tc.method, agent.Reopened)
			assert.Equal(t, "old", agent.ReopenedID)
		})
	}
}
