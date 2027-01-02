package mcp

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/contexttools"
)

func TestGatewayAgentRequestKeepsThePersonsGroups(t *testing.T) {
	req, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, "/", nil,
	)
	require.NoError(t, err)
	req.Header.Set("X-User-Groups", "todos,factory_admin")
	req.Header.Set("X-User-Scopes", "todos:read")

	got := gatewayAgentRequest(req, "person-1")
	user := contexttools.GetValue[domain.User](got.Context(), constants.UserContextKey)
	require.NotNil(t, user)
	assert.Equal(t, []string{"todos"}, user.AppAccess)
	assert.Contains(t, user.Groups, "factory_admin")
	assert.Contains(t, user.Groups, "todos")
	assert.Empty(t, user.WriteAccess)
	assert.True(t, user.CanAccess("todos"))
	assert.False(t, user.CanWrite("todos"))
	assert.True(t, user.Caller().Admin == false)
	assert.Contains(t, user.Caller().Groups, "factory_admin")

	// A raw app group is not an agent grant without its scope.
	req.Header.Set("X-User-Groups", "todos")
	req.Header.Set("X-User-Scopes", "food:read")
	got = gatewayAgentRequest(req, "person-1")
	user = contexttools.GetValue[domain.User](got.Context(), constants.UserContextKey)
	require.NotNil(t, user)
	assert.Contains(t, user.Groups, "todos")
	assert.NotContains(t, user.AppAccess, "todos")
	assert.False(t, user.CanAccess("todos"))
}
