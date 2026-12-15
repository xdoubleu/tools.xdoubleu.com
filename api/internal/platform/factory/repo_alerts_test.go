package factory_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/internal/kit/constants"
	"tools.xdoubleu.com/internal/kit/testhelper"
)

func postRepoAlert(t *testing.T, env jobEnv, repoID, token, body string) int {
	t.Helper()
	ts := httptest.NewServer(testhelper.BuildMux(env.app))
	t.Cleanup(ts.Close)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		ts.URL+"/factory/alerts/"+repoID, strings.NewReader(body))
	require.NoError(t, err)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := ts.Client().Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	return resp.StatusCode
}

func regenerateSecret(t *testing.T, id string) string {
	t.Helper()
	resp, err := repoClient(t).RegenerateAlertSecret(context.Background(),
		&factoryv1.RegenerateAlertSecretRequest{Id: id})
	require.NoError(t, err)
	require.NotEmpty(t, resp.Secret)
	return resp.Secret
}

func TestARepoAlertWithItsSecretQueuesItsRoutine(t *testing.T) {
	env, _, _ := alertEnv(t)
	t.Cleanup(func() { cleanRepos(t) })
	own := seededRepoID(t)
	other := createRepo(t, repoClient(t), validRepo("alerts-other")).Id
	ownSecret := regenerateSecret(t, own)
	otherSecret := regenerateSecret(t, other)

	assert.Equal(t, http.StatusUnauthorized,
		postRepoAlert(t, env, own, "", alertmanagerBody))
	assert.Equal(t, http.StatusUnauthorized,
		postRepoAlert(t, env, own, otherSecret, alertmanagerBody))
	assert.Equal(t, http.StatusUnauthorized,
		postRepoAlert(t, env, "not-a-uuid", ownSecret, alertmanagerBody))
	n, _ := alertJobs(t)
	assert.Equal(t, 0, n)

	// The other repo's own secret is valid, but the routine is not its.
	assert.Equal(t, http.StatusAccepted,
		postRepoAlert(t, env, other, otherSecret, alertmanagerBody))
	n, _ = alertJobs(t)
	assert.Equal(t, 0, n)

	assert.Equal(t, http.StatusAccepted,
		postRepoAlert(t, env, own, ownSecret, alertmanagerBody))
	n, job := alertJobs(t)
	assert.Equal(t, 1, n)
	assert.Equal(t, "HostCPUHigh:a1b2c3d4e5f60708", job.key)
}

func TestRegeneratingTheSecretRevokesTheOldOne(t *testing.T) {
	env, _, _ := alertEnv(t)
	id := seededRepoID(t)
	old := regenerateSecret(t, id)
	fresh := regenerateSecret(t, id)

	assert.Equal(t, http.StatusUnauthorized,
		postRepoAlert(t, env, id, old, alertmanagerBody))
	assert.Equal(t, http.StatusAccepted,
		postRepoAlert(t, env, id, fresh, alertmanagerBody))
	assert.Equal(t, http.StatusBadRequest, postRepoAlert(t, env, id, fresh, "not json"))
}

func TestOnlyABrowserSessionRegeneratesAnAlertSecret(t *testing.T) {
	id := seededRepoID(t)

	_, err := repoClient(t).RegenerateAlertSecret(context.Background(),
		&factoryv1.RegenerateAlertSecretRequest{Id: "not-a-uuid"})
	assert.Equal(t, connect.CodeInvalidArgument, code(err))

	mcp := newRepoClient(t, true, constants.ChannelMCP)
	_, err = mcp.RegenerateAlertSecret(context.Background(),
		&factoryv1.RegenerateAlertSecretRequest{Id: id})
	assert.Equal(t, connect.CodePermissionDenied, code(err))

	_, err = repoClient(t).RegenerateAlertSecret(context.Background(),
		&factoryv1.RegenerateAlertSecretRequest{Id: uuid.NewString()})
	assert.Equal(t, connect.CodeNotFound, code(err))
}
