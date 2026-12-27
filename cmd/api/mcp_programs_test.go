package main

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/identity/pocketid"
	platformmcp "tools.xdoubleu.com/platform/api/mcp"
)

// programAddress is the host the test server answers on; its port doesn't count.
const programAddress = "http://127.0.0.1"

// programToken is a token Pocket ID gave a program for address.
func (f *fakePocketID) programToken(
	t *testing.T, subject, address, scope string,
) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss": f.URL, "aud": []string{address, f.URL}, "sub": subject,
		"exp": time.Now().Add(time.Hour).Unix(), "scope": scope,
	})
	tok.Header["kid"] = "k"
	signed, err := tok.SignedString(f.signer)
	require.NoError(t, err)
	return signed
}

func programServer(t *testing.T) (*fakePocketID, string, string) {
	t.Helper()
	f := usePocketID(t)
	testApp.config.MCPURL = programAddress
	subject := uuid.NewString()
	// Opening the apps once is what makes someone a user of them.
	person, err := testApp.auth.ResolveToken(context.Background(), freshTestUser(t))
	require.NoError(t, err)
	linkPocketID(t, person.ID, subject)
	f.userInfo = map[string]any{
		"sub": subject, "groups": []string{"food", "movies"},
	}
	return f, subject, connectServer(t).URL
}

func TestProgramAddress_LimitsAProgramToItsPermissions(t *testing.T) {
	f, subject, server := programServer(t)
	token := f.programToken(t, subject, programAddress, "openid groups food:read")
	f.programs = map[string]bool{token: true}
	session := mcpSession(t, server, token)

	call := func(name string, args map[string]any) bool {
		//nolint:exhaustruct // a plain call
		result, err := session.CallTool(context.Background(),
			&mcp.CallToolParams{Name: name, Arguments: args})
		require.NoError(t, err)
		return !result.IsError
	}
	assert.True(t, call("food_list_plans", nil), "food:read")
	assert.False(t, call("food_create_recipe", map[string]any{"name": "x"}))
	assert.False(t, call("movies_list_backlog", nil), "not ticked for this program")
}

func TestProgramAddress_RefusesOtherTokens(t *testing.T) {
	f, subject, server := programServer(t)
	good := f.programToken(t, subject, programAddress, "openid groups food:read")
	other := f.programToken(t, subject, "https://other.example.com", "openid groups")
	withdrawn := f.programToken(t, subject, programAddress, "openid groups food:write")
	f.programs = map[string]bool{good: true, other: true}

	status := func(token string) int {
		req, err := http.NewRequestWithContext(
			context.Background(), http.MethodPost, server, nil,
		)
		require.NoError(t, err)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		return res.StatusCode
	}
	assert.NotEqual(t, http.StatusUnauthorized, status(good))
	for name, token := range map[string]string{
		"none": "", "for another address": other, "withdrawn": withdrawn,
		"a session of the apps": freshTestUser(t),
	} {
		assert.Equal(t, http.StatusUnauthorized, status(token), name)
	}
}

func TestProgramAddress_ShowsOnlyWhereToSignIn(t *testing.T) {
	f, _, server := programServer(t)
	res, err := http.Get(server + platformmcp.RootResourceMetadataPath)
	require.NoError(t, err)
	defer res.Body.Close()
	var metadata struct {
		Resource string   `json:"resource"`
		Servers  []string `json:"authorization_servers"`
		Scopes   []string `json:"scopes_supported"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&metadata))
	assert.Equal(t, programAddress, metadata.Resource)
	assert.Equal(t, []string{f.URL}, metadata.Servers)
	assert.Contains(t, metadata.Scopes, "food:read")
	assert.Contains(t, metadata.Scopes, pocketid.AdminGroup+":read")

	for _, path := range []string{appsMCPPath, "/api/version", pocketid.StartPath} {
		res, err = http.Get(server + path)
		require.NoError(t, err)
		_ = res.Body.Close()
		assert.Equal(t, http.StatusNotFound, res.StatusCode, path)
	}
}
