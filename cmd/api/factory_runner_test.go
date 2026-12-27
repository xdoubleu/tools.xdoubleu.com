package main

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/platform/api/domain"
)

func runnerClients(t *testing.T) (
	factoryv1connect.RunnerAdminServiceClient,
	factoryv1connect.RunnerServiceClient,
) {
	t.Helper()
	ts := connectServer(t)
	transport := connecthttp.NewTransport(
		ts.Client(), ts.URL, connecthttp.WithReadMaxBytes(0),
	)
	return factoryv1connect.NewRunnerAdminServiceClient(connect.NewClient(transport)),
		factoryv1connect.NewRunnerServiceClient(connect.NewClient(transport))
}

func resetRunners(t *testing.T) {
	t.Helper()
	_, err := testApp.db.Exec(context.Background(), "DELETE FROM factory.runners")
	require.NoError(t, err)
}

// TestFactoryRunner_PairsThroughTheRealStack uses real admin sessions and the real
// router, so a recent sign-in is what authorises the pairing.
func TestFactoryRunner_PairsThroughTheRealStack(t *testing.T) {
	resetRunners(t)
	t.Cleanup(func() { resetRunners(t) })
	admin := newAgentAdmin(t, domain.RoleAdmin)
	adminClient, runnerClient := runnerClients(t)

	// The same admin, signed in an hour ago.
	cookies, err := testApp.auth.OpenSession(
		context.Background(), admin.userID, time.Now().Add(-time.Hour),
	)
	require.NoError(t, err)
	_, err = adminClient.CreateRunner(
		withCookies(context.Background(), *cookies[0]),
		&factoryv1.CreateRunnerRequest{Name: "Home Mac"})
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))

	created, err := adminClient.CreateRunner(admin.ctx(),
		&factoryv1.CreateRunnerRequest{Name: "Home Mac"})
	require.NoError(t, err)

	// The runner has no session: it pairs with the code alone.
	paired, err := runnerClient.Pair(context.Background(), &factoryv1.PairRequest{
		Code: created.PairingCode, Version: "0.1.0",
	})
	require.NoError(t, err)

	// A heartbeat is held for 20 seconds; the runner hanging up early still
	// counts as a sign of life.
	ctx, info := connect.NewClientContext(context.Background())
	info.RequestHeader().Set("Authorization", "Bearer "+paired.DeviceToken)
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	_, _ = runnerClient.Heartbeat(ctx, &factoryv1.HeartbeatRequest{Version: "0.1.0"})

	listed, err := adminClient.ListRunners(admin.ctx(), &factoryv1.ListRunnersRequest{})
	require.NoError(t, err)
	require.Len(t, listed.Runners, 1)
	assert.True(t, listed.Runners[0].Online)
	assert.Equal(t, "0.1.0", listed.Runners[0].Version)

	_, err = adminClient.RevokeRunner(admin.ctx(),
		&factoryv1.RevokeRunnerRequest{Id: created.Runner.Id})
	require.NoError(t, err)
	listed, err = adminClient.ListRunners(admin.ctx(), &factoryv1.ListRunnersRequest{})
	require.NoError(t, err)
	assert.False(t, listed.Runners[0].Online)
}
