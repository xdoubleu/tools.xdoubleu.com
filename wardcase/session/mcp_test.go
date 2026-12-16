package session_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/internal/ward"
	"tools.xdoubleu.com/wardcase/session"
)

type memStore map[string]string

func (m memStore) Get(name string) (string, error) {
	if v, ok := m[name]; ok {
		return v, nil
	}
	return "", ward.ErrNoSecret
}

func (m memStore) Set(name, value string) error { m[name] = value; return nil }

func (m memStore) Delete(name string) error { delete(m, name); return nil }

const deviceConfig = `
[[mcp]]
name = "posthog"
url = "https://mcp.example.com/posthog"
jobs = true

[[mcp]]
name = "private"
url = "https://mcp.example.com/private"

[[mcp]]
name = "linear"
url = "https://mcp.example.com/linear"
jobs = true
`

// tokenServer accepts refresh tokens starting "refresh-" and refuses any other.
func tokenServer(t *testing.T) *httptest.Server {
	t.Helper()
	handler := func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		w.Header().Set("Content-Type", "application/json")
		if !strings.HasPrefix(r.Form.Get("refresh_token"), "refresh-") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"a","token_type":"Bearer","expires_in":3600}`))
	}
	srv := httptest.NewServer(http.HandlerFunc(handler))
	t.Cleanup(srv.Close)
	return srv
}

func TestJobsGetOnlyTheSignedInServersMarkedForJobs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte(deviceConfig), 0o600))
	store := memStore{}
	tokens := tokenServer(t)
	for _, name := range []string{"posthog", "private"} {
		require.NoError(t, ward.SaveMCP(store, name, ward.MCPCreds{
			ClientID: "id", ClientSecret: "", Resource: "",
			TokenURL:     tokens.URL,
			RefreshToken: "refresh-" + name,
		}))
	}
	before := len(store)

	servers, missing, err := session.JobMCPServersFrom(context.Background(), path, store)
	require.NoError(t, err)

	require.Len(t, servers, 1)
	assert.Equal(t, "posthog", servers[0].Name)
	assert.Equal(t, []string{"linear"}, missing, "marked for jobs, not signed in")
	assert.Len(t, store, before, "reading writes nothing")
}

func TestAnInvalidDeviceConfigIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte("bogus = 1\n"), 0o600))

	_, _, err := session.JobMCPServersFrom(context.Background(), path, memStore{})
	require.ErrorContains(t, err, "unknown setting")
}

func TestNoDeviceConfigMeansNoServers(t *testing.T) {
	servers, missing, err := session.JobMCPServersFrom(
		context.Background(), filepath.Join(t.TempDir(), "none.toml"), memStore{})
	require.NoError(t, err)
	assert.Empty(t, servers)
	assert.Empty(t, missing)
}

func TestTheDeviceServersAreReadFromTheHomeConfig(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	servers, missing, err := session.JobMCPServers(context.Background())
	require.NoError(t, err)
	assert.Empty(t, servers)
	assert.Empty(t, missing)
}

func TestWithoutAHomeDirectoryTheDeviceServersAreAnError(t *testing.T) {
	t.Setenv("HOME", "")

	_, _, err := session.JobMCPServers(context.Background())
	require.Error(t, err)
}

func TestOnlyServersWithNoStoredSignInNeedOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte(deviceConfig), 0o600))
	store := memStore{}
	require.NoError(t, ward.SaveMCP(store, "posthog", ward.MCPCreds{
		ClientID: "id", ClientSecret: "", Resource: "", TokenURL: "https://x/token",
		RefreshToken: "r",
	}))

	needing, err := session.JobMCPNeedingSignInFrom(path, store)

	require.NoError(t, err)
	assert.Equal(t, []string{"linear"}, needing, "private is not for jobs")
}

func TestNeedingSignInReadsTheHomeConfig(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())

	needing, err := session.JobMCPNeedingSignIn()
	require.NoError(t, err)
	assert.Empty(t, needing)

	_, err = session.JobMCPNeedingSignInFrom(
		filepath.Join(t.TempDir(), "bad", "\x00"), memStore{})
	require.Error(t, err)
}

func TestSignInNamesAServerTheConfigLacks(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	err := session.SignInMCP(context.Background(), "nope", nil)
	require.ErrorContains(t, err, `no [[mcp]] named "nope"`)

	t.Setenv("HOME", "")
	require.Error(t, session.SignInMCP(context.Background(), "nope", nil))
}

func TestAnExpiredSignInIsMissingAndForgotten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte(deviceConfig), 0o600))
	store := memStore{}
	require.NoError(t, ward.SaveMCP(store, "posthog", ward.MCPCreds{
		ClientID: "id", ClientSecret: "", Resource: "", TokenURL: tokenServer(t).URL,
		RefreshToken: "expired",
	}))

	servers, missing, err := session.JobMCPServersFrom(context.Background(), path, store)
	require.NoError(t, err)
	assert.Empty(t, servers)
	assert.ElementsMatch(t, []string{"posthog", "linear"}, missing)

	needing, err := session.JobMCPNeedingSignInFrom(path, store)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"posthog", "linear"}, needing, "the menu offers it")
}

type fakeProvider struct{ signedIn map[string]bool }

func (f fakeProvider) Token(
	_ context.Context, c ward.CredentialConfig,
) (string, error) {
	if f.signedIn[c.Name] {
		return "tok", nil
	}
	return "", ward.ErrNotSignedIn
}

func (fakeProvider) Reject(ward.CredentialConfig) {}

func TestJobCredentialsAreTheSignedInJobsEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte(`
[[credential]]
name = "gh"
host = "api.github.com"
source = "gh"
jobs = true

[[credential]]
name = "other"
host = "api.example.com"
source = "gh"
jobs = true

[[credential]]
name = "private"
host = "api.private.com"
source = "gh"
`), 0o600))

	routes, missing, err := session.JobCredentialsFrom(context.Background(), path,
		fakeProvider{signedIn: map[string]bool{"gh": true, "private": true}})

	require.NoError(t, err)
	require.Len(t, routes, 1)
	assert.Equal(t, "gh", routes[0].Name)
	assert.Equal(t, []string{"other"}, missing)
}

func TestJobCredentialsNameAnUnreadableConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte("not = [toml"), 0o600))

	_, _, err := session.JobCredentialsFrom(context.Background(), path,
		fakeProvider{signedIn: nil})

	require.Error(t, err)
}

func TestJobCredentialsReadTheDeviceConfigUnderHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := ward.ConfigPath(home)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(""), 0o600))

	routes, missing, err := session.JobCredentials(context.Background())

	require.NoError(t, err)
	assert.Empty(t, routes)
	assert.Empty(t, missing)
}

func TestMCPForAHostWithItsOwnConfig(t *testing.T) {
	servers := []session.MCPConfig{
		{Name: "posthog", URL: "https://mcp.example.com/posthog", Jobs: true},
		{Name: "private", URL: "https://mcp.example.com/private", Jobs: false},
	}
	store := memStore{}

	got, missing, err := session.MCPServersFor(t.Context(), servers, store)
	require.NoError(t, err)
	assert.Empty(t, got)
	assert.Equal(t, []string{"posthog"}, missing)

	in, err := session.MCPSignedIn(store, "posthog")
	require.NoError(t, err)
	assert.False(t, in)

	require.ErrorContains(t,
		session.SignInMCPFor(t.Context(), servers, store, "nope", nil), "nope")

	store["mcp-posthog"] = `{"refresh_token":"refresh-1"}`
	in, err = session.MCPSignedIn(store, "posthog")
	require.NoError(t, err)
	assert.True(t, in)

	require.NoError(t, session.SignOutMCP(store, "posthog"))
	in, err = session.MCPSignedIn(store, "posthog")
	require.NoError(t, err)
	assert.False(t, in)
	require.ErrorIs(t, func() error { _, e := store.Get("x"); return e }(),
		session.ErrNoSecret)
}
