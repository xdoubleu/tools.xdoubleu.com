package rpc_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/learningpathstest"
	lpdb "tools.xdoubleu.com/apps/learningpaths/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/outbound/todoist"
	learningpathsv1 "tools.xdoubleu.com/gen/learningpaths/v1"
	shareddomain "tools.xdoubleu.com/internal/domain"
	"tools.xdoubleu.com/internal/kit/crypto"
)

func TestGetTodoistConnectionStatus_NotConnected(t *testing.T) {
	client := learningpathstest.NewTodoistClient(getRoutes())

	resp, err := client.GetTodoistConnectionStatus(
		newCtx(),
		&learningpathsv1.GetTodoistConnectionStatusRequest{},
	)
	require.NoError(t, err)
	assert.False(t, resp.Connected)
	assert.Empty(t, resp.ConnectedAt)
}

func TestConnectTodoist_ReturnsAuthorizeURL(t *testing.T) {
	client := learningpathstest.NewTodoistClient(getRoutes())

	resp, err := client.ConnectTodoist(
		newCtx(), &learningpathsv1.ConnectTodoistRequest{},
	)
	require.NoError(t, err)
	assert.Contains(t, resp.AuthorizeUrl, "https://app.todoist.com/oauth/authorize")
	assert.Contains(t, resp.AuthorizeUrl, "state=")
}

func TestDisconnectTodoist_NoOpWhenNotConnected(t *testing.T) {
	client := learningpathstest.NewTodoistClient(getRoutes())

	_, err := client.DisconnectTodoist(
		newCtx(), &learningpathsv1.DisconnectTodoistRequest{},
	)
	assert.NoError(t, err)
}

// TestGetTodoistConnectionStatus_Connected seeds a connection via the
// repository to cover the connected branches of status and disconnect.
func TestGetTodoistConnectionStatus_Connected(t *testing.T) {
	testSealer, err := crypto.New(testCfg.EncryptionKey)
	require.NoError(t, err)
	repo := lpdb.New(testDB, testSealer).OAuthConnections

	//nolint:exhaustruct //other fields unused by this test
	tok := &oauth2.Token{AccessToken: "seeded-access-token"}
	require.NoError(t, repo.Upsert(
		t.Context(), userID, shareddomain.OAuthProviderTodoist, tok,
		todoist.ScopeParam(todoist.RequiredScopes()),
	))
	t.Cleanup(func() {
		_ = repo.Delete(t.Context(), userID, shareddomain.OAuthProviderTodoist)
	})

	client := learningpathstest.NewTodoistClient(getRoutes())
	statusResp, err := client.GetTodoistConnectionStatus(
		newCtx(),
		&learningpathsv1.GetTodoistConnectionStatusRequest{},
	)
	require.NoError(t, err)
	assert.True(t, statusResp.Connected)
	assert.NotEmpty(t, statusResp.ConnectedAt)

	_, err = client.DisconnectTodoist(
		newCtx(), &learningpathsv1.DisconnectTodoistRequest{},
	)
	require.NoError(t, err)

	statusResp, err = client.GetTodoistConnectionStatus(
		newCtx(),
		&learningpathsv1.GetTodoistConnectionStatusRequest{},
	)
	require.NoError(t, err)
	assert.False(t, statusResp.Connected)
}
