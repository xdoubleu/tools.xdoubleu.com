package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	observabilityv1 "tools.xdoubleu.com/gen/observability/v1"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/github"
	"tools.xdoubleu.com/platform/api/oauthconn"
	obs "tools.xdoubleu.com/platform/api/obs"
)

// githubScopes is read from the real config so tests can't drift.
//
//nolint:gochecknoglobals // fixture mirroring production config
var githubScopes = github.OAuthConfig("", "", "").Scopes

func TestProviderOptionsError_DecryptFailed(t *testing.T) {
	err := obs.ProviderOptionsError(domain.ErrDecryptFailed)
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	assert.NotErrorIs(
		t, err, domain.ErrDecryptFailed,
		"the client-facing message must not leak the internal sentinel/cause",
	)
}

func TestProviderOptionsError_NotConnected(t *testing.T) {
	err := obs.ProviderOptionsError(oauthconn.ErrNotConnected)
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
}

func TestProviderOptionsError_OtherError(t *testing.T) {
	err := obs.ProviderOptionsError(errors.New("boom"))
	assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
}

func clearOAuthConnections(t *testing.T) {
	t.Helper()
	_, err := testApp.db.Exec(t.Context(), "DELETE FROM global.oauth_connections")
	require.NoError(t, err)
}

func TestListOAuthConnections_AsAdmin_NoneConnected(t *testing.T) {
	promoteToFactoryAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	clearOAuthConnections(t)

	req := &observabilityv1.ListOAuthConnectionsRequest{}
	resp, err := observabilityClient(
		t,
	).ListOAuthConnections(withCookies(context.Background(), accessToken), req)
	require.NoError(t, err)

	require.Len(t, resp.Connections, 2)
	for _, c := range resp.Connections {
		assert.False(t, c.Connected)
		assert.Empty(t, c.ConnectedBy)
	}
}

func TestListOAuthConnections_AsAdmin_OneConnected(t *testing.T) {
	promoteToFactoryAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	clearOAuthConnections(t)

	require.NoError(t, testApp.oauthConnRepo.Upsert(
		t.Context(),
		domain.OAuthProviderGithub,
		&oauth2.Token{ //nolint:exhaustruct // other fields unused in test
			AccessToken: "tok",
		},
		testUserID,
		githubScopes,
	))

	req := &observabilityv1.ListOAuthConnectionsRequest{}
	resp, err := observabilityClient(
		t,
	).ListOAuthConnections(withCookies(context.Background(), accessToken), req)
	require.NoError(t, err)

	for _, c := range resp.Connections {
		if c.Provider == string(domain.OAuthProviderGithub) {
			assert.True(t, c.Connected)
			assert.NotEmpty(t, c.ConnectedAt)
		} else {
			assert.False(t, c.Connected)
		}
	}
}

func TestListOAuthConnections_AsAdmin_StaleScope(t *testing.T) {
	promoteToFactoryAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	clearOAuthConnections(t)

	tok := (&oauth2.Token{ //nolint:exhaustruct // other fields unused in test
		AccessToken: "tok",
	}).WithExtra(map[string]any{"scope": "org:read"})
	require.NoError(t, testApp.oauthConnRepo.Upsert(
		t.Context(), domain.OAuthProviderSentry, tok, testUserID, nil,
	))

	req := &observabilityv1.ListOAuthConnectionsRequest{}
	resp, err := observabilityClient(
		t,
	).ListOAuthConnections(withCookies(context.Background(), accessToken), req)
	require.NoError(t, err)

	for _, c := range resp.Connections {
		if c.Provider == string(domain.OAuthProviderSentry) {
			assert.False(
				t,
				c.Connected,
				"a connection missing a currently-required scope must show as not connected",
			)
		}
	}
}

// GitHub echoes a normalized scope (`repo` subsumes `security_events`); that
// must still count as connected.
func TestListOAuthConnections_NormalizedGrantedScope_ShowsConnected(t *testing.T) {
	promoteToFactoryAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	clearOAuthConnections(t)

	tok := (&oauth2.Token{ //nolint:exhaustruct // other fields unused in test
		AccessToken: "tok",
	}).WithExtra(map[string]any{"scope": "repo"})
	require.NoError(t, testApp.oauthConnRepo.Upsert(
		t.Context(), domain.OAuthProviderGithub, tok, testUserID, githubScopes,
	))

	req := &observabilityv1.ListOAuthConnectionsRequest{}
	resp, err := observabilityClient(
		t,
	).ListOAuthConnections(withCookies(context.Background(), accessToken), req)
	require.NoError(t, err)

	for _, c := range resp.Connections {
		if c.Provider != string(domain.OAuthProviderGithub) {
			continue
		}
		assert.True(
			t, c.Connected,
			"a connection authorized with every required scope must show as "+
				"connected even when the provider's echoed scope omits one",
		)
		assert.Equal(t, "repo", c.GrantedScope)
		assert.Equal(t, strings.Join(githubScopes, " "), c.RequestedScope)
		assert.Equal(t, strings.Join(githubScopes, " "), c.RequiredScope)
	}
}

// TestListOAuthConnections_StaleScope_ReportsScopes: stale connections report
// their scopes.
func TestListOAuthConnections_StaleScope_ReportsScopes(t *testing.T) {
	promoteToFactoryAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	clearOAuthConnections(t)

	require.NoError(t, testApp.oauthConnRepo.Upsert(
		t.Context(),
		domain.OAuthProviderGithub,
		&oauth2.Token{ //nolint:exhaustruct // other fields unused in test
			AccessToken: "tok",
		},
		testUserID,
		[]string{"repo"},
	))

	req := &observabilityv1.ListOAuthConnectionsRequest{}
	resp, err := observabilityClient(
		t,
	).ListOAuthConnections(withCookies(context.Background(), accessToken), req)
	require.NoError(t, err)

	for _, c := range resp.Connections {
		if c.Provider != string(domain.OAuthProviderGithub) {
			continue
		}
		assert.False(t, c.Connected)
		assert.Equal(t, "repo", c.RequestedScope)
		assert.Equal(t, strings.Join(githubScopes, " "), c.RequiredScope)
	}
}

func TestListOAuthConnections_NonAdmin(t *testing.T) {
	demoteToUser(t)

	req := &observabilityv1.ListOAuthConnectionsRequest{}
	_, err := observabilityClient(
		t,
	).ListOAuthConnections(withCookies(context.Background(), accessToken), req)
	requirePermissionDenied(t, err)
}

func TestDisconnectOAuthConnection_AsAdmin(t *testing.T) {
	promoteToFactoryAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	clearOAuthConnections(t)

	require.NoError(t, testApp.oauthConnRepo.Upsert(
		t.Context(),
		domain.OAuthProviderGithub,
		&oauth2.Token{ //nolint:exhaustruct // other fields unused in test
			AccessToken: "tok",
		},
		testUserID,
		githubScopes,
	))

	req := &observabilityv1.DisconnectOAuthConnectionRequest{
		Provider: string(domain.OAuthProviderGithub),
	}
	_, err := observabilityClient(
		t,
	).DisconnectOAuthConnection(withCookies(context.Background(), accessToken), req)
	require.NoError(t, err)

	_, _, err = testApp.oauthConnRepo.Get(t.Context(), domain.OAuthProviderGithub)
	assert.Error(t, err, "connection should be gone after disconnect")
}

func TestDisconnectOAuthConnection_NonAdmin(t *testing.T) {
	demoteToUser(t)

	req := &observabilityv1.DisconnectOAuthConnectionRequest{
		Provider: string(domain.OAuthProviderGithub),
	}
	_, err := observabilityClient(
		t,
	).DisconnectOAuthConnection(withCookies(context.Background(), accessToken), req)
	requirePermissionDenied(t, err)
}

// TestProtoProviderConfig_TodoistReturnsNil hits a case unreachable via RPC.
func TestProtoProviderConfig_TodoistReturnsNil(t *testing.T) {
	got := obs.ProtoProviderConfig(domain.OAuthProviderTodoist, []byte(`{"x":1}`))
	assert.Nil(t, got)
}

// TestGetProviderOptions_TodoistIsUnknown: Todoist is rejected like any
// unknown provider.
func TestGetProviderOptions_TodoistIsUnknown(t *testing.T) {
	promoteToFactoryAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	req := &observabilityv1.GetProviderOptionsRequest{
		Provider: "todoist",
	}
	_, err := observabilityClient(
		t,
	).GetProviderOptions(withCookies(context.Background(), accessToken), req)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

// TestSetProviderConfig_TodoistIsUnknown: same, via SetProviderConfig.
func TestSetProviderConfig_TodoistIsUnknown(t *testing.T) {
	promoteToFactoryAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	req := &observabilityv1.SetProviderConfigRequest{
		Provider: "todoist",
	}
	_, err := observabilityClient(
		t,
	).SetProviderConfig(withCookies(context.Background(), accessToken), req)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}
